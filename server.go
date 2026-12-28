package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/jewellery-stock-huid-making-charge/internal/jewel"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large.
const maxBodyBytes = 2 << 20 // 2 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab from reading somebody's stock list and customer names.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/valuation", s.handleValuation)
	s.mux.HandleFunc("GET /api/huids", s.handleHUIDs)
	s.mux.HandleFunc("GET /api/day", s.handleDay)
	s.mux.HandleFunc("GET /api/documents", s.handleDocuments)
	s.mux.HandleFunc("GET /api/document", s.handleDocument)
	s.mux.HandleFunc("GET /api/document.txt", s.handleDocumentText)

	s.mux.HandleFunc("PUT /api/shop", s.handlePutShop)
	s.mux.HandleFunc("PUT /api/taxes", s.handlePutTaxes)
	s.mux.HandleFunc("PUT /api/valuation-basis", s.handlePutBasis)
	s.mux.HandleFunc("PUT /api/purity", s.handlePutPurity)
	s.mux.HandleFunc("DELETE /api/purity", s.handleDeletePurity)
	s.mux.HandleFunc("POST /api/purity/seed-update", s.handleSeedUpdate)
	s.mux.HandleFunc("POST /api/rate", s.handlePostRate)
	s.mux.HandleFunc("PUT /api/piece", s.handlePutPiece)
	s.mux.HandleFunc("DELETE /api/piece", s.handleDeletePiece)
	s.mux.HandleFunc("POST /api/quote", s.handleQuote)
	s.mux.HandleFunc("POST /api/invoice", s.handleIssue)
	s.mux.HandleFunc("POST /api/correction", s.handleCorrect)
}

// ---------- reads ----------

// pieceView is a piece with the two facts that are derived rather than stored:
// whether a bill has been issued for it, and what state its HUID is in.
type pieceView struct {
	jewel.Piece
	NetWeightMg   jewel.Milligrams `json:"netWeightMg"`
	HUIDState     jewel.HUIDState  `json:"huidState"`
	SoldOnInvoice string           `json:"soldOnInvoice"`
	Sold          bool             `json:"sold"`
	PurityLabel   string           `json:"purityLabel"`
	Fineness      int32            `json:"finenessPerMille"`
	Metal         jewel.Metal      `json:"metal"`
}

type rateView struct {
	jewel.Rate
	// AtPurity is what a gram of each grade in the book comes to at this
	// rate. It is sent so the interface can show it the moment a rate is
	// typed — a 22-carat figure entered in the fine-rate box is then obvious
	// on the screen rather than on somebody's bill.
	AtPurity map[string]jewel.Paise `json:"atPurity"`
}

type stateResponse struct {
	Today          jewel.Date           `json:"today"`
	DataFile       string               `json:"dataFile"`
	Notes          []string             `json:"notes"`
	Shop           jewel.Shop           `json:"shop"`
	Taxes          jewel.TaxRates       `json:"taxes"`
	Purities       []jewel.Purity       `json:"purities"`
	Metals         []jewel.Metal        `json:"metals"`
	Rates          []rateView           `json:"rates"`
	CurrentRates   map[string]rateView  `json:"currentRates"`
	Pieces         []pieceView          `json:"pieces"`
	ValuationBasis jewel.ValuationBasis `json:"valuationBasis"`
	BasisNote      string               `json:"basisNote"`
	HUIDNote       string               `json:"huidNote"`
	LayoutNotice   string               `json:"layoutNotice"`
	LayoutVersion  string               `json:"layoutVersion"`
	Rounding       string               `json:"rounding"`
	Unconfirmed    []string             `json:"unconfirmedTaxRates"`
	MakingGSTRule  string               `json:"makingGstRule"`
	MakingGSTSrc   string               `json:"makingGstSource"`
	MakingWarning  string               `json:"makingGstWarning"`
	SeedUpdates    []jewel.SeedUpdate   `json:"seedUpdates"`
	Documents      []jewel.DocumentView `json:"documents"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := jewel.Today()
	out := stateResponse{
		Today:         today,
		DataFile:      s.store.Path(),
		Notes:         s.store.Notes(),
		HUIDNote:      jewel.HUIDNote,
		LayoutNotice:  jewel.LayoutDisclosure,
		LayoutVersion: jewel.LayoutVersion,
		Rounding:      string(jewel.HalfUp),
		Purities:      []jewel.Purity{},
		Rates:         []rateView{},
		CurrentRates:  map[string]rateView{},
		Pieces:        []pieceView{},
		Documents:     []jewel.DocumentView{},
		Metals:        []jewel.Metal{},
		MakingGSTRule: jewel.JewellerySaleGSTRule,
		MakingGSTSrc:  jewel.JewellerySaleGSTSource,
		SeedUpdates:   []jewel.SeedUpdate{},
	}

	s.store.Read(func(reg *jewel.Register) {
		out.Shop = reg.Shop
		out.Taxes = reg.Taxes
		out.Purities = append(out.Purities, reg.Purities.Grades...)
		out.ValuationBasis = reg.ValuationBasis
		out.BasisNote = reg.ValuationBasis.Describe()
		out.Unconfirmed = reg.Taxes.Unconfirmed(true, true)
		out.MakingWarning = reg.Taxes.MakingMismatch()
		out.SeedUpdates = append(out.SeedUpdates, reg.Purities.SeedUpdates()...)
		out.Documents = reg.View()

		atPurity := func(rate jewel.Rate) map[string]jewel.Paise {
			m := map[string]jewel.Paise{}
			for _, g := range reg.Purities.Grades {
				if g.Metal == rate.Metal {
					m[g.Code] = rate.AtPurity(g.FinenessPerMille)
				}
			}
			return m
		}
		for _, rate := range reg.Rates.Rates {
			out.Rates = append(out.Rates, rateView{Rate: rate, AtPurity: atPurity(rate)})
		}
		// Every metal the shop has a grade for, so a metal with no rate yet is
		// visible as missing rather than absent from the screen.
		seen := map[jewel.Metal]bool{}
		for _, g := range reg.Purities.Grades {
			if seen[g.Metal] {
				continue
			}
			seen[g.Metal] = true
			out.Metals = append(out.Metals, g.Metal)
			if rate, ok := reg.Rates.On(g.Metal, today); ok {
				out.CurrentRates[string(g.Metal)] = rateView{Rate: rate, AtPurity: atPurity(rate)}
			}
		}
		for _, p := range reg.Pieces {
			number, sold := reg.SoldOn(p.Tag)
			view := pieceView{
				Piece: p, NetWeightMg: p.NetWeightMg(), HUIDState: p.HUIDState(),
				SoldOnInvoice: number, Sold: sold,
			}
			if g, ok := reg.Purities.Find(p.PurityCode); ok {
				view.PurityLabel, view.Fineness, view.Metal = g.Label, g.FinenessPerMille, g.Metal
			}
			out.Pieces = append(out.Pieces, view)
		}
	})
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleValuation(w http.ResponseWriter, r *http.Request) {
	asOf, err := dayParam(r, "asOf")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out jewel.Valuation
	s.store.Read(func(reg *jewel.Register) { out = reg.Valuation(asOf) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleHUIDs(w http.ResponseWriter, r *http.Request) {
	var out jewel.HUIDBoard
	s.store.Read(func(reg *jewel.Register) { out = reg.HUIDs() })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	day, err := dayParam(r, "day")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out jewel.DayBook
	s.store.Read(func(reg *jewel.Register) { out = reg.Day(day) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	out := []jewel.DocumentView{}
	s.store.Read(func(reg *jewel.Register) { out = append(out, reg.View()...) })
	writeJSON(w, http.StatusOK, out)
}

type documentResponse struct {
	jewel.DocumentView
	// Derivations is each line written out the way a customer checks it.
	Derivations [][]string `json:"derivations"`
	// Printed is the whole bill as plain text, exactly as it would print.
	Printed string `json:"printed"`
}

func (s *Server) handleDocument(w http.ResponseWriter, r *http.Request) {
	number := strings.TrimSpace(r.URL.Query().Get("number"))
	var out documentResponse
	found := false
	s.store.Read(func(reg *jewel.Register) {
		for _, v := range reg.View() {
			if strings.EqualFold(v.Number, number) {
				out.DocumentView, found = v, true
				out.Printed = jewel.Render(v.Document, reg.Shop)
				for _, line := range v.Lines {
					out.Derivations = append(out.Derivations, line.Derivation())
				}
				return
			}
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no document numbered %q on this register", number))
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDocumentText(w http.ResponseWriter, r *http.Request) {
	number := strings.TrimSpace(r.URL.Query().Get("number"))
	var printed string
	s.store.Read(func(reg *jewel.Register) {
		if doc, ok := reg.FindDocument(number); ok {
			printed = jewel.Render(doc, reg.Shop)
		}
	})
	if printed == "" {
		writeError(w, http.StatusNotFound, fmt.Errorf("there is no document numbered %q on this register", number))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// The filename carries the document number, which is this tool's own
	// series, and nothing about the customer.
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeNumber(number)+".txt"))
	_, _ = io.WriteString(w, printed)
}

// safeNumber keeps a document number to the characters this tool's own series
// uses, so nothing a caller sends can reach into a header.
func safeNumber(raw string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "document"
	}
	return b.String()
}

// ---------- writes ----------

func (s *Server) handlePutShop(w http.ResponseWriter, r *http.Request) {
	var in jewel.Shop
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *jewel.Register) error {
		reg.Shop = in.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutTaxes(w http.ResponseWriter, r *http.Request) {
	var in jewel.TaxRates
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := in.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *jewel.Register) error {
		reg.Taxes = in.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePutBasis(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Basis string `json:"basis"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// An unknown basis is refused here, on the server, rather than trusted
	// from the form.
	basis, err := jewel.ParseValuationBasis(in.Basis)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *jewel.Register) error {
		reg.ValuationBasis = basis
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

type purityRequest struct {
	jewel.Purity
	// ConfirmOnly ticks the confirmation without changing the figures.
	ConfirmOnly bool `json:"confirmOnly"`
}

func (s *Server) handlePutPurity(w http.ResponseWriter, r *http.Request) {
	var in purityRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *jewel.Register) error {
		if in.ConfirmOnly {
			if !reg.Purities.Confirm(in.Code, in.Confirmed) {
				return fmt.Errorf("%q is not a purity grade in this shop's book", in.Code)
			}
			return nil
		}
		_, err := reg.Purities.Put(in.Purity)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// handleSeedUpdate is the owner's one action to take the current BIS seed
// figures for grades still saved at this tool's old carat ÷ 24 seed.
func (s *Server) handleSeedUpdate(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Write(func(reg *jewel.Register) error {
		if len(reg.Purities.ApplySeedUpdates()) == 0 {
			return fmt.Errorf("no saved purity grade is still at this tool's old seed figure")
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handleDeletePurity(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if err := s.store.Write(func(reg *jewel.Register) error {
		if !reg.Purities.Remove(code) {
			return fmt.Errorf("%q is not a purity grade in this shop's book", code)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	s.handleState(w, r)
}

func (s *Server) handlePostRate(w http.ResponseWriter, r *http.Request) {
	var in jewel.Rate
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved jewel.Rate
	if err := s.store.Write(func(reg *jewel.Register) error {
		var err error
		saved, err = reg.Rates.Put(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutPiece(w http.ResponseWriter, r *http.Request) {
	var in jewel.Piece
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved jewel.Piece
	if err := s.store.Write(func(reg *jewel.Register) error {
		var err error
		saved, err = reg.PutPiece(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeletePiece(w http.ResponseWriter, r *http.Request) {
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	if err := s.store.Write(func(reg *jewel.Register) error { return reg.RemovePiece(tag) }); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": tag})
}

// handleQuote prices a bill and records nothing. This is what the counter shows
// before anybody commits.
func (s *Server) handleQuote(w http.ResponseWriter, r *http.Request) {
	var in jewel.IssueRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out documentResponse
	var failed error
	s.store.Read(func(reg *jewel.Register) {
		doc, err := reg.Quote(in, jewel.Today())
		if err != nil {
			failed = err
			return
		}
		out.DocumentView = jewel.DocumentView{Document: doc, Effective: true}
		out.Printed = jewel.Render(doc, reg.Shop)
		for _, line := range doc.Lines {
			out.Derivations = append(out.Derivations, line.Derivation())
		}
	})
	if failed != nil {
		writeError(w, http.StatusBadRequest, failed)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleIssue(w http.ResponseWriter, r *http.Request) {
	var in jewel.IssueRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out documentResponse
	if err := s.store.Write(func(reg *jewel.Register) error {
		doc, err := reg.Issue(in, jewel.Today())
		if err != nil {
			return err
		}
		out.DocumentView = jewel.DocumentView{Document: doc, Effective: true}
		out.Printed = jewel.Render(doc, reg.Shop)
		for _, line := range doc.Lines {
			out.Derivations = append(out.Derivations, line.Derivation())
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type correctionRequest struct {
	Supersedes string             `json:"supersedes"`
	Reason     string             `json:"reason"`
	Bill       jewel.IssueRequest `json:"bill"`
}

func (s *Server) handleCorrect(w http.ResponseWriter, r *http.Request) {
	var in correctionRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out documentResponse
	if err := s.store.Write(func(reg *jewel.Register) error {
		doc, err := reg.Correct(in.Supersedes, in.Reason, in.Bill, jewel.Today())
		if err != nil {
			return err
		}
		out.DocumentView = jewel.DocumentView{Document: doc, Effective: true}
		out.Printed = jewel.Render(doc, reg.Shop)
		for _, line := range doc.Lines {
			out.Derivations = append(out.Derivations, line.Derivation())
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// dayParam reads a date from the query, defaulting to today.
func dayParam(r *http.Request, name string) (jewel.Date, error) {
	raw := r.URL.Query().Get(name)
	if strings.TrimSpace(raw) == "" {
		return jewel.Today(), nil
	}
	parsed, err := jewel.ParseDate(raw)
	if err != nil {
		return jewel.Date{}, err
	}
	if parsed.Zero() {
		return jewel.Today(), nil
	}
	return parsed, nil
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
