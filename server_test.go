package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/jewellery-stock-huid-making-charge/internal/jewel"
)

func newTestServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(filepath.Join(dir, "book.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}}), store
}

func do(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, reader)
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func mustDo(t *testing.T, s *Server, method, target string, body any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, s, method, target, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s = %d: %s", method, target, rec.Code, rec.Body.String())
	}
	return rec
}

// stockUpTheShop drives the API the way the interface does, so the test covers
// the wire shapes rather than the domain a second time.
func stockUpTheShop(t *testing.T, s *Server) {
	t.Helper()
	mustDo(t, s, "PUT", "/api/shop", jewel.Shop{Name: "Test Jewellers", Place: "Mysuru", GSTIN: "29ABCDE1234F1Z5"})
	mustDo(t, s, "PUT", "/api/purity", map[string]any{
		"code": "22K", "label": "22 carat gold", "metal": "gold", "finenessPerMille": 916, "confirmed": true,
	})
	mustDo(t, s, "POST", "/api/rate", map[string]any{
		"metal": "gold", "perGramFinePaise": 750000, "effectiveOn": jewel.Today().String(), "source": "association board",
	})
	taxes := jewel.DefaultTaxRates()
	taxes.Metal.BasisPoints, taxes.Metal.Confirmed = 300, true
	taxes.Making.BasisPoints, taxes.Making.Confirmed = 300, true
	taxes.Hallmarking.BasisPoints, taxes.Hallmarking.Confirmed = 1800, true
	mustDo(t, s, "PUT", "/api/taxes", taxes)
	mustDo(t, s, "PUT", "/api/piece", map[string]any{
		"tag": "B-101", "description": "Plain bangle", "purityCode": "22K",
		"grossWeightMg": 12500, "stoneWeightMg": 2300, "stoneNote": "kundan stones",
		"huid": "ab 12 34", "costPaise": 6500000,
		"making": map[string]any{"basis": "per-gram", "perGramPaise": 50000},
	})
}

func TestStateIsServedWithTheNoticesAttached(t *testing.T) {
	s, store := newTestServer(t)
	stockUpTheShop(t, s)

	var state stateResponse
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/state", nil).Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.DataFile != store.Path() {
		t.Errorf("the interface must know which file it is editing: %q", state.DataFile)
	}
	if state.HUIDNote != jewel.HUIDNote || state.LayoutNotice != jewel.LayoutDisclosure {
		t.Error("the notices must travel with the state so the UI cannot forget them")
	}
	if state.Rounding != string(jewel.HalfUp) {
		t.Errorf("the rounding mode must be stated in the interface: %q", state.Rounding)
	}
	if len(state.Pieces) != 1 {
		t.Fatalf("pieces = %d", len(state.Pieces))
	}
	piece := state.Pieces[0]
	if piece.HUID != "AB1234" {
		t.Errorf("the HUID should be normalised on the way in: %q", piece.HUID)
	}
	if piece.NetWeightMg != 10200 || piece.Fineness != 916 || piece.Metal != jewel.Gold {
		t.Errorf("the derived figures should be on the piece view: %+v", piece)
	}
	if piece.Sold {
		t.Error("nothing has been billed yet")
	}
	// The sanity figure that catches a 22-carat rate typed into the fine box.
	if got := state.CurrentRates["gold"].AtPurity["22K"]; got != 687000 {
		t.Errorf("the per-gram price at 22K = %d, want 687000", got)
	}
}

func TestQuoteRecordsNothing(t *testing.T) {
	s, _ := newTestServer(t)
	stockUpTheShop(t, s)

	rec := mustDo(t, s, "POST", "/api/quote", jewel.IssueRequest{
		IssuedOn: jewel.Today(),
		Customer: jewel.Customer{Name: "A Customer"},
		Lines:    []jewel.LineRequest{{Tag: "B-101", HallmarkingPaise: 4500}},
	})
	var quoted documentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &quoted); err != nil {
		t.Fatal(err)
	}
	if quoted.Totals.TotalPaise == 0 {
		t.Fatal("a quote should price the bill")
	}
	if len(quoted.Derivations) != 1 || len(quoted.Derivations[0]) == 0 {
		t.Error("a quote should carry the derivation the customer checks")
	}

	var state stateResponse
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/state", nil).Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Documents) != 0 {
		t.Errorf("a quote must not appear on the register: %d documents", len(state.Documents))
	}
}

func TestIssueThenPrintThroughTheAPI(t *testing.T) {
	s, _ := newTestServer(t)
	stockUpTheShop(t, s)

	rec := mustDo(t, s, "POST", "/api/invoice", jewel.IssueRequest{
		IssuedOn: jewel.Today(),
		Customer: jewel.Customer{Name: "A Customer", Place: "Mysuru"},
		Lines:    []jewel.LineRequest{{Tag: "B-101", HallmarkingPaise: 4500}},
	})
	var issued documentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}
	if issued.Status != jewel.StatusFinal {
		t.Errorf("with every figure confirmed the bill should be final: %v", issued.DraftReasons)
	}
	// 7007400 metal + 510000 making + 4500 hallmarking
	// + 210222 + 15300 + 810 GST = 7748232
	if issued.Totals.TotalPaise != 7748232 {
		t.Errorf("total = %d paise, want 7748232", issued.Totals.TotalPaise)
	}

	text := mustDo(t, s, "GET", "/api/document.txt?number="+issued.Number, nil)
	if ct := text.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("the printable bill should be text/plain, got %q", ct)
	}
	if !strings.Contains(text.Body.String(), jewel.LayoutDisclosure) {
		t.Error("the printable bill must carry the layout notice")
	}
	// The filename must carry the document number and nothing about anybody.
	if cd := text.Header().Get("Content-Disposition"); !strings.Contains(cd, issued.Number) || strings.Contains(cd, "Customer") {
		t.Errorf("Content-Disposition = %q", cd)
	}

	// The piece is now shown as sold, by replay.
	var state stateResponse
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/state", nil).Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if !state.Pieces[0].Sold || state.Pieces[0].SoldOnInvoice != issued.Number {
		t.Errorf("the piece should read as sold on %s: %+v", issued.Number, state.Pieces[0])
	}
}

func TestTheAPIRefusesWhatItDoesNotKnowRatherThanGuessing(t *testing.T) {
	s, _ := newTestServer(t)
	stockUpTheShop(t, s)

	// Trap 12: a placeholder <option> label arriving as its own value.
	for _, bad := range []struct {
		method, target string
		body           any
	}{
		{"PUT", "/api/valuation-basis", map[string]string{"basis": "— choose a basis —"}},
		{"PUT", "/api/valuation-basis", map[string]string{"basis": ""}},
		{"PUT", "/api/piece", map[string]any{"tag": "X", "purityCode": "— choose —", "grossWeightMg": 1000}},
		{"PUT", "/api/piece", map[string]any{"tag": "X", "purityCode": "22K", "grossWeightMg": 1000,
			"making": map[string]any{"basis": "Per gram", "perGramPaise": 1}}},
		{"POST", "/api/rate", map[string]any{"metal": "gold", "perGramFinePaise": 750000}}, // no date
		{"PUT", "/api/taxes", map[string]any{"metal": map[string]any{"basisPoints": 10001}}},
	} {
		rec := do(t, s, bad.method, bad.target, bad.body)
		if rec.Code == http.StatusOK {
			t.Errorf("%s %s with %v should have been refused", bad.method, bad.target, bad.body)
		}
		if !strings.Contains(rec.Body.String(), "error") {
			t.Errorf("a refusal should say what was wrong: %s", rec.Body.String())
		}
	}
}

func TestAnUnknownFieldInTheBodyIsRefused(t *testing.T) {
	s, _ := newTestServer(t)
	rec := do(t, s, "PUT", "/api/shop", map[string]any{"name": "X", "sneaky": true})
	if rec.Code == http.StatusOK {
		t.Error("an unknown field should be refused rather than ignored")
	}
}

func TestBillingWithNoRateIsRefusedOverTheWire(t *testing.T) {
	s, _ := newTestServer(t)
	mustDo(t, s, "PUT", "/api/purity", map[string]any{
		"code": "22K", "label": "22 carat gold", "metal": "gold", "finenessPerMille": 916, "confirmed": true,
	})
	mustDo(t, s, "PUT", "/api/piece", map[string]any{
		"tag": "B-101", "purityCode": "22K", "grossWeightMg": 12500,
	})
	rec := do(t, s, "POST", "/api/invoice", jewel.IssueRequest{
		IssuedOn: jewel.Today(), Lines: []jewel.LineRequest{{Tag: "B-101"}},
	})
	if rec.Code == http.StatusOK {
		t.Fatal("a bill with no rate entered must be refused, not priced at nought")
	}
	if !strings.Contains(rec.Body.String(), "rate") {
		t.Errorf("the refusal should name the missing rate: %s", rec.Body.String())
	}
}

func TestValuationAndHUIDBoardOverTheWire(t *testing.T) {
	s, _ := newTestServer(t)
	stockUpTheShop(t, s)
	mustDo(t, s, "PUT", "/api/piece", map[string]any{
		"tag": "C-202", "description": "Chain", "purityCode": "22K", "grossWeightMg": 8000,
	}) // no HUID recorded

	var valuation jewel.Valuation
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/valuation", nil).Body.Bytes(), &valuation); err != nil {
		t.Fatal(err)
	}
	if valuation.Basis != jewel.BasisMetalRate || valuation.BasisNote == "" {
		t.Errorf("the basis must be on the face of the valuation: %+v", valuation.Basis)
	}
	if valuation.TotalPaise != 12503400 {
		t.Errorf("stock at the metal rate = %d, want 12503400", valuation.TotalPaise)
	}

	mustDo(t, s, "PUT", "/api/valuation-basis", map[string]string{"basis": "cost"})
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/valuation", nil).Body.Bytes(), &valuation); err != nil {
		t.Fatal(err)
	}
	if valuation.Basis != jewel.BasisCost {
		t.Error("the basis change did not take")
	}
	// C-202 has no cost recorded, so it is named rather than counted at nought.
	if len(valuation.NotValued) != 1 || !strings.Contains(valuation.NotValued[0], "C-202") {
		t.Errorf("a piece with no cost must be named: %v", valuation.NotValued)
	}

	var board jewel.HUIDBoard
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/huids", nil).Body.Bytes(), &board); err != nil {
		t.Fatal(err)
	}
	if len(board.NotRecorded) != 1 || board.NotRecorded[0].Tag != "C-202" {
		t.Errorf("not recorded = %+v", board.NotRecorded)
	}
	if board.Note != jewel.HUIDNote {
		t.Error("the board must carry the note")
	}
}

func TestMissingDocumentIs404(t *testing.T) {
	s, _ := newTestServer(t)
	for _, target := range []string{"/api/document?number=INV-2026-9999", "/api/document.txt?number=NOPE"} {
		if rec := do(t, s, "GET", target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", target, rec.Code)
		}
	}
}

func TestSafeNumberKeepsAHeaderClean(t *testing.T) {
	for in, want := range map[string]string{
		"INV-2026-0001":       "INV-2026-0001",
		`inv"; drop table --`: "INVDROPTABLE--",
		"../../etc/passwd":    "ETCPASSWD",
		"":                    "document",
	} {
		if got := safeNumber(in); got != want {
			t.Errorf("safeNumber(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTheInterfaceIsServedFromTheBinary(t *testing.T) {
	s, _ := newTestServer(t)
	rec := do(t, s, "GET", "/", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "doctype") {
		t.Errorf("the embedded interface should be served: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("the local tool still sets its headers")
	}
}

// ---------- the store ----------

func TestTheStoreWritesAtomicallyAndOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("opening the tool should not create the file")
	}
	if err := store.Write(func(r *jewel.Register) error {
		r.Shop = jewel.Shop{Name: "Test Jewellers"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the file holds customers' names; mode = %v, want 0600", mode)
	}
	// No temporary file left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the directory should hold only the data file: %v", entries)
	}
}

func TestABrokenDataFileStopsTheToolRatherThanStartingEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, []byte("{ this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a data file that will not parse must stop the tool, not be started over")
	}
}

func TestAnEmptyDataFileIsAnEmptyBook(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Read(func(r *jewel.Register) {
		if len(r.Purities.Grades) == 0 {
			t.Error("an empty book should still start with the seeded purity grades")
		}
		if r.Taxes.Metal.Confirmed || r.Taxes.Metal.BasisPoints != 0 {
			t.Error("an empty book must ship no confirmed tax rate")
		}
	})
}

func TestTheRegisterSurvivesARestart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}})
	stockUpTheShop(t, s)
	var issued documentResponse
	if err := json.Unmarshal(mustDo(t, s, "POST", "/api/invoice", jewel.IssueRequest{
		IssuedOn: jewel.Today(), Lines: []jewel.LineRequest{{Tag: "B-101", HallmarkingPaise: 4500}},
	}).Body.Bytes(), &issued); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *jewel.Register) {
		back, ok := r.FindDocument(issued.Number)
		if !ok {
			t.Fatal("the invoice did not survive the restart")
		}
		if back.Totals.TotalPaise != issued.Totals.TotalPaise {
			t.Errorf("total after restart = %d, was %d", back.Totals.TotalPaise, issued.Totals.TotalPaise)
		}
		if back.Lines[0].RatePerGramFinePaise != 750000 || back.Lines[0].FinenessPerMille != 916 {
			t.Error("the frozen rate and fineness did not survive the restart")
		}
	})
}

// A data file saved before 29 December 2026 holds the old carat ÷ 24 seed and
// may hold 5% on making. Both are named in the state, nothing changes on load,
// and the seed is taken with one call.
func TestOldSeedAndMakingRateAreNamedAndTakenOnRequest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "book.json")
	old := `{"purities":{"grades":[{"code":"14K","label":"14 carat gold","metal":"gold","finenessPerMille":583,` +
		`"basis":"arithmetic conversion from carat (carat ÷ 24), rounded down as the trade quotes it — confirm against the mark on your own stock before you bill at it"}]},` +
		`"taxes":{"metal":{"basisPoints":300,"confirmed":true},"making":{"basisPoints":500,"confirmed":true},"hallmarking":{}},` +
		`"pieces":[],"documents":[],"valuationBasis":"metal-rate"}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(store, fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}})

	var state stateResponse
	if err := json.Unmarshal(mustDo(t, s, "GET", "/api/state", nil).Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.SeedUpdates) != 2 || state.Purities[0].FinenessPerMille != 583 {
		t.Fatalf("seed updates = %+v, purities = %+v", state.SeedUpdates, state.Purities)
	}
	if !strings.Contains(state.MakingWarning, "5.00%") || state.MakingGSTRule == "" {
		t.Errorf("the 5%% making rate must be named: %q", state.MakingWarning)
	}
	if state.Taxes.Making.BasisPoints != 500 {
		t.Error("the saved rate must not change on its own")
	}

	if err := json.Unmarshal(mustDo(t, s, "POST", "/api/purity/seed-update", nil).Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.SeedUpdates) != 0 {
		t.Errorf("nothing should be left: %+v", state.SeedUpdates)
	}
	if rec := do(t, s, "POST", "/api/purity/seed-update", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("a second call has nothing to take: %d", rec.Code)
	}
}
