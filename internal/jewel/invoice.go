package jewel

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ---------- the invoice register ----------
//
// A tax invoice is a legal document, so this register is APPEND-ONLY. There is
// no method on this type that edits a document, no method that deletes one and
// no way to issue one with a date in the past. Look for them: Issue and Correct
// are the only two writers, and both only append.
//
// A mistake is put right by issuing a CORRECTION: a new document that names the
// one it supersedes and says why. Both stay on the register and both print. The
// original is marked superseded when it is shown — and that mark is DERIVED by
// looking for the document that supersedes it, not written onto the original,
// because writing onto the original would be the very edit this register
// refuses.
//
// Totals across the register are derived by replaying the documents every time
// they are asked for. Nothing here keeps a running total.

// DocKind is what a document is.
type DocKind string

const (
	// KindInvoice is a tax invoice.
	KindInvoice DocKind = "invoice"
	// KindCorrection is a document issued to correct an earlier one, naming
	// it and superseding it. It restates the lines as they should have been.
	KindCorrection DocKind = "correction"
)

// DocStatus is whether a document is a final tax invoice or a draft.
type DocStatus string

const (
	// StatusFinal means every figure the document depends on was confirmed by
	// the owner at the moment it was issued.
	StatusFinal DocStatus = "final"
	// StatusDraft means at least one figure was unconfirmed. The document is
	// still recorded — a bill handed over is a fact whatever its state — but
	// it prints DRAFT across the face of it and lists what is unconfirmed.
	StatusDraft DocStatus = "draft"
)

// Customer is who the bill is made out to. These details are the shop's
// customer's, they stay in the local data file, and nothing here goes anywhere
// near a network. The README names who can read that file.
type Customer struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	// GSTIN is recorded as typed if the customer gives one. This tool does
	// not validate it and does not look it up.
	GSTIN string `json:"gstin"`
	Phone string `json:"phone"`
}

// Normalise tidies the fields.
func (c Customer) Normalise() Customer {
	c.Name = trim(c.Name)
	c.Place = trim(c.Place)
	c.GSTIN = strings.ToUpper(trim(c.GSTIN))
	c.Phone = trim(c.Phone)
	return c
}

// Totals is the foot of a document. It is stamped onto the document at issue
// because it is part of the paper the customer was given, and a test in this
// package re-adds the lines of every document and asserts the stamped totals
// still match them exactly.
type Totals struct {
	GoodsValuePaise  Paise      `json:"goodsValuePaise"`
	MakingPaise      Paise      `json:"makingPaise"`
	HallmarkPaise    Paise      `json:"hallmarkingPaise"`
	GoodsGSTPaise    Paise      `json:"goodsGstPaise"`
	MakingGSTPaise   Paise      `json:"makingGstPaise"`
	HallmarkGSTPaise Paise      `json:"hallmarkingGstPaise"`
	TotalGSTPaise    Paise      `json:"totalGstPaise"`
	TotalPaise       Paise      `json:"totalPaise"`
	NetWeightMg      Milligrams `json:"netWeightMg"`
	ChargedWeightMg  Milligrams `json:"chargedWeightMg"`
}

// sumLines adds the lines up. Integers throughout, so the lines sum to the
// total exactly and there is nothing left over to absorb.
func sumLines(lines []Line) Totals {
	var t Totals
	for _, l := range lines {
		t.GoodsValuePaise += l.GoodsValuePaise
		t.MakingPaise += l.MakingPaise
		t.HallmarkPaise += l.HallmarkPaise
		t.GoodsGSTPaise += l.GoodsGST
		t.MakingGSTPaise += l.MakingGST
		t.HallmarkGSTPaise += l.HallmarkGST
		t.NetWeightMg += l.NetWeightMg
		t.ChargedWeightMg += l.ChargedWeightMg
	}
	t.TotalGSTPaise = t.GoodsGSTPaise + t.MakingGSTPaise + t.HallmarkGSTPaise
	t.TotalPaise = t.GoodsValuePaise + t.MakingPaise + t.HallmarkPaise + t.TotalGSTPaise
	return t
}

// Document is one invoice or one correction, with everything it was worked out
// from frozen into it.
type Document struct {
	Number string    `json:"number"`
	Kind   DocKind   `json:"kind"`
	Status DocStatus `json:"status"`
	// DraftReasons names every figure that was unconfirmed at issue. Empty on
	// a final document.
	DraftReasons []string `json:"draftReasons"`
	// IssuedOn is the business date on the face of the bill, as asserted by
	// the owner. RecordedAt is when this tool wrote the row. They are
	// separate fields, separately labelled, always.
	IssuedOn   Date     `json:"issuedOn"`
	RecordedAt Stamp    `json:"recordedAt"`
	Customer   Customer `json:"customer"`
	Lines      []Line   `json:"lines"`
	Totals     Totals   `json:"totals"`
	// Supersedes is the number of the document this one corrects, on a
	// correction. Empty on an invoice.
	Supersedes string `json:"supersedes"`
	// Reason is why the correction was issued, printed on it.
	Reason string `json:"reason"`
	// LayoutVersion names the invoice layout this document was printed under,
	// so a document printed under an older layout still says which one.
	LayoutVersion string `json:"layoutVersion"`
	// Note is the shop's own note on the bill.
	Note string `json:"note"`
}

// HUIDSummary counts the three HUID states across the document's lines, for the
// face of the bill. A count of pieces with no HUID recorded is reported as
// exactly that, and never as a compliance finding either way.
func (d Document) HUIDSummary() map[HUIDState]int {
	out := map[HUIDState]int{HUIDRecorded: 0, HUIDNotRecorded: 0, HUIDMalformed: 0}
	for _, l := range d.Lines {
		out[l.HUIDState]++
	}
	return out
}

// Register is the whole of the shop's book: its stock, its purity grades, its
// rate history, its tax parameters and its documents.
type Register struct {
	Shop      Shop       `json:"shop"`
	Purities  PurityBook `json:"purities"`
	Rates     RateBook   `json:"rates"`
	Taxes     TaxRates   `json:"taxes"`
	Pieces    []Piece    `json:"pieces"`
	Documents []Document `json:"documents"`
	// ValuationBasis is the one basis this shop values its stock on, chosen
	// explicitly. It is stored here, shown on every valuation, and never
	// mixed with the other basis in one figure.
	ValuationBasis ValuationBasis `json:"valuationBasis"`
}

// Shop is the seller's own details, printed on every bill.
type Shop struct {
	Name  string `json:"name"`
	Place string `json:"place"`
	// GSTIN is recorded as typed. Not validated, not looked up.
	GSTIN string `json:"gstin"`
	Phone string `json:"phone"`
	// BISRegistration is the shop's BIS registration number as printed on
	// its own certificate, recorded here so it can appear on the bill.
	// Recorded only — this tool cannot verify it.
	BISRegistration string `json:"bisRegistration"`
}

// Normalise tidies the shop's details.
func (s Shop) Normalise() Shop {
	s.Name, s.Place, s.Phone = trim(s.Name), trim(s.Place), trim(s.Phone)
	s.GSTIN = strings.ToUpper(trim(s.GSTIN))
	s.BISRegistration = trim(s.BISRegistration)
	return s
}

// New builds an empty register with the seeded purity grades, no rates, and
// every tax rate at nought and unconfirmed.
func New() *Register {
	return &Register{
		Purities:       PurityBook{Grades: SeedPurities()},
		Taxes:          DefaultTaxRates(),
		Pieces:         []Piece{},
		Documents:      []Document{},
		ValuationBasis: BasisMetalRate,
	}
}

// Normalise tidies a register loaded from disk and reports anything it had to
// drop, so a hand-edited file cannot quietly produce a wrong bill.
func (r *Register) Normalise() []string {
	var notes []string
	r.Shop = r.Shop.Normalise()
	r.Taxes = r.Taxes.Normalise()
	if len(r.Purities.Grades) == 0 {
		r.Purities.Grades = SeedPurities()
	}
	for _, code := range r.Purities.Normalise() {
		notes = append(notes, fmt.Sprintf("purity grade %q was dropped: its fineness is not a usable figure", code))
	}
	kept := r.Pieces[:0]
	seen := map[string]bool{}
	for _, p := range r.Pieces {
		p = p.Normalise()
		key := strings.ToLower(p.Tag)
		if err := p.Validate(); err != nil {
			notes = append(notes, fmt.Sprintf("piece %q was dropped: %v", p.Tag, err))
			continue
		}
		if seen[key] {
			notes = append(notes, fmt.Sprintf("piece %q appears twice; the later row was dropped", p.Tag))
			continue
		}
		seen[key] = true
		kept = append(kept, p)
	}
	r.Pieces = kept
	r.Rates.sort()
	if r.ValuationBasis != BasisCost && r.ValuationBasis != BasisMetalRate {
		r.ValuationBasis = BasisMetalRate
	}
	sort.SliceStable(r.Documents, func(i, j int) bool { return r.Documents[i].Number < r.Documents[j].Number })
	// Documents are NOT normalised, repaired or re-priced. They are what was
	// issued. A document that will not parse stops the load in the store
	// rather than being quietly fixed here.
	return notes
}

// ---------- stock ----------

// FindPiece returns the piece with that tag.
func (r *Register) FindPiece(tag string) (Piece, bool) {
	tag = trim(tag)
	for _, p := range r.Pieces {
		if strings.EqualFold(p.Tag, tag) {
			return p, true
		}
	}
	return Piece{}, false
}

// PutPiece adds or replaces a piece. Stock is a working list, not a legal
// register: a tag can be re-weighed and re-described. A piece that a bill has
// already been issued for cannot be changed, because that would change what
// the stock list says about something the invoice register has frozen.
func (r *Register) PutPiece(in Piece) (Piece, error) {
	in = in.Normalise()
	if err := in.Validate(); err != nil {
		return Piece{}, err
	}
	if _, ok := r.Purities.Find(in.PurityCode); !ok {
		return Piece{}, fmt.Errorf("piece %s: %q is not a purity grade in this shop's book", in.Tag, in.PurityCode)
	}
	for i, p := range r.Pieces {
		if strings.EqualFold(p.Tag, in.Tag) {
			if number, sold := r.SoldOn(in.Tag); sold {
				return Piece{}, fmt.Errorf("piece %s was billed on %s and cannot be changed; issue a correction to that document instead",
					in.Tag, number)
			}
			if in.RecordedAt == "" {
				in.RecordedAt = p.RecordedAt
			}
			r.Pieces[i] = in
			return in, nil
		}
	}
	if len(r.Pieces) >= MaxPieces {
		return Piece{}, fmt.Errorf("this tool holds at most %d pieces", MaxPieces)
	}
	if in.RecordedAt == "" {
		in.RecordedAt = NowStamp()
	}
	r.Pieces = append(r.Pieces, in)
	return in, nil
}

// RemovePiece drops a piece that has never been billed. A piece that has been
// billed stays, because the invoice points at it.
func (r *Register) RemovePiece(tag string) error {
	if number, sold := r.SoldOn(tag); sold {
		return fmt.Errorf("piece %s was billed on %s and stays on the register", trim(tag), number)
	}
	for i, p := range r.Pieces {
		if strings.EqualFold(p.Tag, trim(tag)) {
			r.Pieces = append(r.Pieces[:i], r.Pieces[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("no piece is tagged %q", trim(tag))
}

// SoldOn replays the documents and reports the number of the effective
// document that billed a tag. Derived every time, never stored.
func (r *Register) SoldOn(tag string) (string, bool) {
	tag = trim(tag)
	superseded := r.supersededNumbers()
	for _, d := range r.Documents {
		if superseded[d.Number] {
			continue
		}
		for _, l := range d.Lines {
			if strings.EqualFold(l.Tag, tag) {
				return d.Number, true
			}
		}
	}
	return "", false
}

// supersededNumbers is the set of document numbers that a later correction has
// superseded.
func (r *Register) supersededNumbers() map[string]bool {
	out := map[string]bool{}
	for _, d := range r.Documents {
		if d.Kind == KindCorrection && d.Supersedes != "" {
			out[d.Supersedes] = true
		}
	}
	return out
}

// ---------- issuing ----------

// IssueRequest is a whole bill as the counter asks for it.
type IssueRequest struct {
	IssuedOn Date          `json:"issuedOn"`
	Customer Customer      `json:"customer"`
	Lines    []LineRequest `json:"lines"`
	Note     string        `json:"note"`
}

// Issue prices a bill from today's figures, freezes every one of them onto it,
// and appends it to the register.
//
// It refuses a date before the last document already issued and a date in the
// future: an invoice register that can be back-dated is not a register.
func (r *Register) Issue(req IssueRequest, today Date) (Document, error) {
	return r.issue(req, today, KindInvoice, "", "")
}

// Correct issues a new document that supersedes an earlier one. The earlier
// document is not touched. The correction carries its own full set of lines —
// what the bill should have said — and the reason it was needed.
func (r *Register) Correct(supersedes, reason string, req IssueRequest, today Date) (Document, error) {
	supersedes = trim(supersedes)
	reason = trim(reason)
	if reason == "" {
		return Document{}, fmt.Errorf("a correction has to say why it was issued")
	}
	original, ok := r.FindDocument(supersedes)
	if !ok {
		return Document{}, fmt.Errorf("there is no document numbered %q to correct", supersedes)
	}
	if r.supersededNumbers()[original.Number] {
		return Document{}, fmt.Errorf("%s has already been superseded; correct the document that replaced it", original.Number)
	}
	return r.issue(req, today, KindCorrection, original.Number, reason)
}

func (r *Register) issue(req IssueRequest, today Date, kind DocKind, supersedes, reason string) (Document, error) {
	doc, err := r.build(req, today, kind, supersedes, reason)
	if err != nil {
		return Document{}, err
	}
	r.Documents = append(r.Documents, doc)
	return doc, nil
}

// Quote prices a bill exactly as issuing it would, and appends nothing. It is
// what the counter shows the customer before anybody commits: the same
// arithmetic, the same draft reasons, the same derivation, and no entry on the
// register. The number it shows is the number the bill WOULD take.
func (r *Register) Quote(req IssueRequest, today Date) (Document, error) {
	return r.build(req, today, KindInvoice, "", "")
}

// build does all the work and appends nothing.
func (r *Register) build(req IssueRequest, today Date, kind DocKind, supersedes, reason string) (Document, error) {
	if len(r.Documents) >= MaxInvoices {
		return Document{}, fmt.Errorf("this tool holds at most %d documents", MaxInvoices)
	}
	if len(req.Lines) == 0 {
		return Document{}, fmt.Errorf("a bill needs at least one line")
	}
	if len(req.Lines) > MaxLines {
		return Document{}, fmt.Errorf("a bill here holds at most %d lines", MaxLines)
	}

	issuedOn := req.IssuedOn
	if issuedOn.Zero() {
		issuedOn = today
	}
	if issuedOn.After(today) {
		return Document{}, fmt.Errorf("%s is in the future; a bill is issued on the day it is issued", issuedOn)
	}
	if last, ok := r.lastIssued(); ok && issuedOn.Before(last) {
		return Document{}, fmt.Errorf("the last document on this register is dated %s, so %s would be back-dating; this register does not allow it",
			last, issuedOn)
	}

	lines := make([]Line, 0, len(req.Lines))
	usesMaking, usesHallmarking := false, false
	var unconfirmedPurity []string
	seenTag := map[string]bool{}

	for _, lr := range req.Lines {
		piece, ok := r.FindPiece(lr.Tag)
		if !ok {
			return Document{}, fmt.Errorf("no piece is tagged %q", trim(lr.Tag))
		}
		if seenTag[strings.ToLower(piece.Tag)] {
			return Document{}, fmt.Errorf("piece %s is on this bill twice", piece.Tag)
		}
		seenTag[strings.ToLower(piece.Tag)] = true
		if kind == KindInvoice {
			if number, sold := r.SoldOn(piece.Tag); sold {
				return Document{}, fmt.Errorf("piece %s was already billed on %s", piece.Tag, number)
			}
		}
		purity, ok := r.Purities.Find(piece.PurityCode)
		if !ok {
			return Document{}, fmt.Errorf("piece %s is recorded at purity %q, which is not in this shop's book — add the grade back or re-tag the piece",
				piece.Tag, piece.PurityCode)
		}
		rate, ok := r.Rates.On(purity.Metal, issuedOn)
		if !ok {
			return Document{}, fmt.Errorf("no %s rate has been entered for %s or any earlier day — enter the day's rate before billing",
				purity.Metal, issuedOn)
		}

		making := piece.Making
		if lr.Making != nil {
			making = lr.Making.Normalise()
		}
		if err := making.Validate(); err != nil {
			return Document{}, fmt.Errorf("piece %s: %w", piece.Tag, err)
		}
		wastage := piece.WastageBp
		if lr.WastageBp != nil {
			wastage = *lr.WastageBp
		}
		if err := checkWastage(wastage); err != nil {
			return Document{}, fmt.Errorf("piece %s: %w", piece.Tag, err)
		}
		if err := checkAmount(lr.HallmarkingPaise, fmt.Sprintf("piece %s hallmarking charge", piece.Tag)); err != nil {
			return Document{}, err
		}

		line, err := priceLine(piece, purity, rate, making, wastage, lr.HallmarkingPaise, r.Taxes)
		if err != nil {
			return Document{}, err
		}
		if line.MakingPaise > 0 {
			usesMaking = true
		}
		if line.HallmarkPaise > 0 {
			usesHallmarking = true
		}
		if !purity.Confirmed {
			unconfirmedPurity = append(unconfirmedPurity,
				fmt.Sprintf("the fineness of %s (%d/1000) is still this tool's seeded figure", purity.Code, purity.FinenessPerMille))
		}
		lines = append(lines, line)
	}

	doc := Document{
		Number:        r.nextNumber(issuedOn, kind),
		Kind:          kind,
		IssuedOn:      issuedOn,
		RecordedAt:    NowStamp(),
		Customer:      req.Customer.Normalise(),
		Lines:         lines,
		Totals:        sumLines(lines),
		Supersedes:    supersedes,
		Reason:        reason,
		LayoutVersion: LayoutVersion,
		Note:          trim(req.Note),
	}

	// Structurally blocking: a figure the owner has not confirmed makes this a
	// draft, and a draft prints DRAFT. Nothing here refuses to record the
	// bill — a bill handed over is a fact — but nothing here calls it final
	// either.
	doc.DraftReasons = append(doc.DraftReasons, r.Taxes.Unconfirmed(usesMaking, usesHallmarking)...)
	doc.DraftReasons = append(doc.DraftReasons, dedupe(unconfirmedPurity)...)
	if r.Shop.Name == "" {
		doc.DraftReasons = append(doc.DraftReasons, "the shop's own name and details have not been entered")
	}
	if len(doc.DraftReasons) == 0 {
		doc.Status = StatusFinal
		doc.DraftReasons = []string{}
	} else {
		doc.Status = StatusDraft
	}
	return doc, nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// lastIssued is the business date of the most recently issued document, used to
// refuse back-dating.
func (r *Register) lastIssued() (Date, bool) {
	var last Date
	found := false
	for _, d := range r.Documents {
		if !found || d.IssuedOn.After(last) {
			last, found = d.IssuedOn, true
		}
	}
	return last, found
}

// numberPrefix is this tool's own numbering scheme, stated as such: INV- for an
// invoice and CRN- for a correction, the calendar year, and a sequence that
// never repeats and never has a gap. It is not a prescribed series.
func numberPrefix(kind DocKind) string {
	if kind == KindCorrection {
		return "CRN"
	}
	return "INV"
}

// nextNumber is the next number in the series, read off the register every
// time rather than stored, so a number can never be handed out twice.
func (r *Register) nextNumber(on Date, kind DocKind) string {
	prefix := fmt.Sprintf("%s-%04d-", numberPrefix(kind), on.Year)
	highest := 0
	for _, d := range r.Documents {
		if !strings.HasPrefix(d.Number, prefix) {
			continue
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(d.Number, prefix)); err == nil && n > highest {
			highest = n
		}
	}
	return fmt.Sprintf("%s%04d", prefix, highest+1)
}

// FindDocument returns a document by number.
func (r *Register) FindDocument(number string) (Document, bool) {
	number = trim(number)
	for _, d := range r.Documents {
		if strings.EqualFold(d.Number, number) {
			return d, true
		}
	}
	return Document{}, false
}

// DocumentView is a document as it is shown: the frozen document plus the two
// facts that are derived from the rest of the register rather than stored on
// it.
type DocumentView struct {
	Document
	// SupersededBy is the number of the correction that replaced it, derived
	// by replay. Never written onto the document.
	SupersededBy string `json:"supersededBy"`
	// Effective is whether this document still counts towards the day's
	// takings: a superseded one does not.
	Effective bool `json:"effective"`
}

// View builds the shown form of every document, newest first.
func (r *Register) View() []DocumentView {
	bySupersedes := map[string]string{}
	for _, d := range r.Documents {
		if d.Kind == KindCorrection && d.Supersedes != "" {
			bySupersedes[d.Supersedes] = d.Number
		}
	}
	out := make([]DocumentView, 0, len(r.Documents))
	for _, d := range r.Documents {
		by := bySupersedes[d.Number]
		out = append(out, DocumentView{Document: d, SupersededBy: by, Effective: by == ""})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].RecordedAt > out[j].RecordedAt })
	return out
}

// DayBook is the takings for a business date, derived by replaying the
// documents that are still effective. There is no stored running total
// anywhere in this tool.
type DayBook struct {
	Day            Date     `json:"day"`
	Documents      int      `json:"documents"`
	Drafts         int      `json:"drafts"`
	Superseded     int      `json:"superseded"`
	Totals         Totals   `json:"totals"`
	PiecesNoHUID   int      `json:"piecesWithNoHuidRecorded"`
	PiecesBadHUID  int      `json:"piecesWithMalformedHuid"`
	RoundingUsed   string   `json:"roundingUsed"`
	DraftDocuments []string `json:"draftDocuments"`
}

// Day replays the register for one business date.
func (r *Register) Day(day Date) DayBook {
	out := DayBook{Day: day, RoundingUsed: string(HalfUp), DraftDocuments: []string{}}
	superseded := r.supersededNumbers()
	var lines []Line
	for _, d := range r.Documents {
		if !d.IssuedOn.Equal(day) {
			continue
		}
		if superseded[d.Number] {
			out.Superseded++
			continue
		}
		out.Documents++
		if d.Status == StatusDraft {
			out.Drafts++
			out.DraftDocuments = append(out.DraftDocuments, d.Number)
		}
		lines = append(lines, d.Lines...)
	}
	for _, l := range lines {
		switch l.HUIDState {
		case HUIDNotRecorded:
			out.PiecesNoHUID++
		case HUIDMalformed:
			out.PiecesBadHUID++
		}
	}
	out.Totals = sumLines(lines)
	return out
}
