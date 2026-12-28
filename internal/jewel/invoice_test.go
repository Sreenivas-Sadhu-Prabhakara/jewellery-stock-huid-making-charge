package jewel

import (
	"encoding/json"
	"strings"
	"testing"
)

// shopWithStock builds a register ready to bill: a shop, confirmed purity,
// today's rate, confirmed tax rates and two pieces.
func shopWithStock(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Shop = Shop{Name: "Test Jewellers", Place: "Mysuru", GSTIN: "29ABCDE1234F1Z5"}
	r.Taxes = confirmedTaxes(300, 300, 1800)
	r.Purities = PurityBook{Grades: []Purity{purity22K()}}
	if _, err := r.Rates.Put(rateToday()); err != nil {
		t.Fatal(err)
	}
	for _, p := range []Piece{
		{
			Tag: "B-101", Description: "Plain bangle", PurityCode: "22K",
			GrossWeightMg: gross22K, StoneWeightMg: stones22K, StoneNote: "kundan stones",
			StoneValuePaise: 200000, HUID: "AB1234",
			Making: Making{Basis: MakingPerGram, PerGramPaise: 50000}, CostPaise: 6500000,
		},
		{
			Tag: "C-202", Description: "Chain", PurityCode: "22K",
			GrossWeightMg: 8000, HUID: "", // no HUID recorded, on purpose
			Making: Making{Basis: MakingFlat, FlatPaise: 120000}, CostPaise: 4800000,
		},
	} {
		if _, err := r.PutPiece(p); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func today() Date { return MustParseDate("2026-12-15") }

func issueOne(t *testing.T, r *Register, lines ...LineRequest) Document {
	t.Helper()
	doc, err := r.Issue(IssueRequest{
		IssuedOn: today(),
		Customer: Customer{Name: "A Customer", Place: "Mysuru"},
		Lines:    lines,
	}, today())
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// ---------- the rate is stamped at the moment of billing ----------

// This is the test the whole design turns on. The owner enters the day's rate;
// it is frozen onto the bill; a later rate change must not touch it.
func TestChangingTheRateLeavesIssuedBillsByteIdentical(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r,
		LineRequest{Tag: "B-101", HallmarkingPaise: 4500},
		LineRequest{Tag: "C-202"})

	before, err := json.Marshal(r.Documents)
	if err != nil {
		t.Fatal(err)
	}
	beforeText := Render(doc, r.Shop)

	// The rate moves — three times, in both directions, including a rate for
	// an earlier day and a correction of the very day the bill was issued on.
	for _, rate := range []Rate{
		{Metal: Gold, PerGramFinePaise: 900000, EffectiveOn: MustParseDate("2026-12-16")},
		{Metal: Gold, PerGramFinePaise: 400000, EffectiveOn: MustParseDate("2026-12-15")},
		{Metal: Gold, PerGramFinePaise: 10, EffectiveOn: MustParseDate("2026-12-01")},
	} {
		if _, err := r.Rates.Put(rate); err != nil {
			t.Fatal(err)
		}
	}
	// And so do the purity and the tax rates.
	if _, err := r.Purities.Put(Purity{Code: "22K", Label: "22 carat gold", Metal: Gold, FinenessPerMille: 500, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	r.Taxes = confirmedTaxes(9900, 9900, 9900)
	r.Normalise()

	after, err := json.Marshal(r.Documents)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("an issued invoice changed when the rate changed.\nbefore: %s\nafter:  %s", before, after)
	}

	// And the document re-read from the register still prints identically.
	reread, ok := r.FindDocument(doc.Number)
	if !ok {
		t.Fatal("the document went missing")
	}
	if got := Render(reread, r.Shop); got != beforeText {
		t.Error("an issued invoice prints differently after the rate changed")
	}
	if reread.Lines[0].RatePerGramFinePaise != fineGoldRate {
		t.Errorf("the frozen rate changed: %d", reread.Lines[0].RatePerGramFinePaise)
	}
	if reread.Lines[0].FinenessPerMille != 916 {
		t.Errorf("the frozen fineness changed: %d", reread.Lines[0].FinenessPerMille)
	}
	if reread.Totals.TotalPaise != doc.Totals.TotalPaise {
		t.Errorf("the frozen total changed: %d then %d", doc.Totals.TotalPaise, reread.Totals.TotalPaise)
	}
}

// ---------- the lines add up to the total ----------

func TestTheLinesSumExactlyToTheInvoiceTotal(t *testing.T) {
	r := shopWithStock(t)
	// Three lines with awkward figures, so every component needs rounding.
	third := Piece{
		Tag: "R-303", Description: "Ring", PurityCode: "22K",
		GrossWeightMg: 3337, StoneWeightMg: 411, StoneValuePaise: 77777,
		Making: Making{Basis: MakingPerGram, PerGramPaise: 33333}, WastageBp: 137,
		HUID: "ZZ9999",
	}
	if _, err := r.PutPiece(third); err != nil {
		t.Fatal(err)
	}
	doc := issueOne(t, r,
		LineRequest{Tag: "B-101", HallmarkingPaise: 4500},
		LineRequest{Tag: "C-202", HallmarkingPaise: 3300},
		LineRequest{Tag: "R-303", HallmarkingPaise: 999})

	var goods, making, hallmark, gst, total Paise
	for _, l := range doc.Lines {
		goods += l.GoodsValuePaise
		making += l.MakingPaise
		hallmark += l.HallmarkPaise
		gst += l.TotalGST
		total += l.LineTotal
	}
	if goods != doc.Totals.GoodsValuePaise || making != doc.Totals.MakingPaise ||
		hallmark != doc.Totals.HallmarkPaise || gst != doc.Totals.TotalGSTPaise {
		t.Errorf("a component total does not match the lines: %+v", doc.Totals)
	}
	if total != doc.Totals.TotalPaise {
		t.Errorf("the line totals sum to %d but the invoice total is %d — there is a rounding crumb",
			total, doc.Totals.TotalPaise)
	}
	if doc.Totals.TotalPaise != goods+making+hallmark+gst {
		t.Errorf("the invoice total is not the sum of its parts: %+v", doc.Totals)
	}
}

// Every stamped total on the register must still equal a fresh replay of its
// own lines — a stored total that has drifted from its lines is the bug this
// guards.
func TestStampedTotalsAlwaysMatchAReplayOfTheirLines(t *testing.T) {
	r := shopWithStock(t)
	issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	issueOne(t, r, LineRequest{Tag: "C-202"})
	for _, d := range r.Documents {
		if got := sumLines(d.Lines); got != d.Totals {
			t.Errorf("%s: stamped %+v, replay %+v", d.Number, d.Totals, got)
		}
	}
}

// ---------- append-only ----------

func TestBackDatingIsRefused(t *testing.T) {
	r := shopWithStock(t)
	issueOne(t, r, LineRequest{Tag: "B-101"})

	_, err := r.Issue(IssueRequest{
		IssuedOn: MustParseDate("2026-12-14"),
		Lines:    []LineRequest{{Tag: "C-202"}},
	}, today())
	if err == nil {
		t.Fatal("a bill dated before the last one on the register should be refused")
	}
	if !strings.Contains(err.Error(), "back-dating") {
		t.Errorf("the refusal should say why: %v", err)
	}
}

func TestAFutureDateIsRefused(t *testing.T) {
	r := shopWithStock(t)
	_, err := r.Issue(IssueRequest{
		IssuedOn: MustParseDate("2027-01-01"),
		Lines:    []LineRequest{{Tag: "B-101"}},
	}, today())
	if err == nil {
		t.Fatal("a bill dated in the future should be refused")
	}
}

func TestTheSamePieceCannotBeBilledTwice(t *testing.T) {
	r := shopWithStock(t)
	issueOne(t, r, LineRequest{Tag: "B-101"})
	if _, err := r.Issue(IssueRequest{IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}}}, today()); err == nil {
		t.Error("a piece already billed should not be billable again")
	}
	if _, err := r.Issue(IssueRequest{
		IssuedOn: today(),
		Lines:    []LineRequest{{Tag: "C-202"}, {Tag: "C-202"}},
	}, today()); err == nil {
		t.Error("the same piece twice on one bill should be refused")
	}
}

func TestABilledPieceCannotBeEditedOrRemoved(t *testing.T) {
	r := shopWithStock(t)
	issueOne(t, r, LineRequest{Tag: "B-101"})

	piece, _ := r.FindPiece("B-101")
	piece.GrossWeightMg = 99000
	if _, err := r.PutPiece(piece); err == nil {
		t.Error("a piece an invoice points at should not be editable")
	}
	if err := r.RemovePiece("B-101"); err == nil {
		t.Error("a piece an invoice points at should not be removable")
	}
	// An unbilled one still is.
	if err := r.RemovePiece("C-202"); err != nil {
		t.Errorf("an unbilled piece should still be removable: %v", err)
	}
}

func TestNumbersAreSequentialAndNeverReused(t *testing.T) {
	r := shopWithStock(t)
	first := issueOne(t, r, LineRequest{Tag: "B-101"})
	second := issueOne(t, r, LineRequest{Tag: "C-202"})
	if first.Number != "INV-2026-0001" || second.Number != "INV-2026-0002" {
		t.Errorf("numbering went wrong: %q then %q", first.Number, second.Number)
	}
	correction, err := r.Correct(first.Number, "wrong weight recorded", IssueRequest{
		IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}},
	}, today())
	if err != nil {
		t.Fatal(err)
	}
	if correction.Number != "CRN-2026-0001" {
		t.Errorf("a correction should have its own series, got %q", correction.Number)
	}
	if _, ok := r.FindDocument("INV-2026-0002"); !ok {
		t.Error("the second invoice should still hold its number after a correction was issued")
	}
}

// ---------- corrections ----------

func TestACorrectionSupersedesWithoutTouchingTheOriginal(t *testing.T) {
	r := shopWithStock(t)
	original := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	frozen, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}

	correction, err := r.Correct(original.Number, "hallmarking charge was not agreed", IssueRequest{
		IssuedOn: today(),
		Customer: Customer{Name: "A Customer"},
		Lines:    []LineRequest{{Tag: "B-101"}},
	}, today())
	if err != nil {
		t.Fatal(err)
	}

	// The original is untouched on disk.
	stillThere, _ := r.FindDocument(original.Number)
	again, err := json.Marshal(stillThere)
	if err != nil {
		t.Fatal(err)
	}
	if string(frozen) != string(again) {
		t.Error("issuing a correction changed the original document")
	}

	// Superseded is DERIVED, not stored on the original.
	if stillThere.Supersedes != "" {
		t.Error("the original must not have been marked")
	}
	views := map[string]DocumentView{}
	for _, v := range r.View() {
		views[v.Number] = v
	}
	if views[original.Number].SupersededBy != correction.Number {
		t.Errorf("the original should be shown as superseded by %s, got %q",
			correction.Number, views[original.Number].SupersededBy)
	}
	if views[original.Number].Effective {
		t.Error("a superseded document must not count as effective")
	}
	if !views[correction.Number].Effective {
		t.Error("the correction should be the effective document")
	}
	if correction.Kind != KindCorrection || correction.Reason == "" {
		t.Error("a correction must say that it is one and why")
	}

	// Both still print.
	if !strings.Contains(Render(correction, r.Shop), "SUPERSEDES "+original.Number) {
		t.Error("a correction must name the document it supersedes on its face")
	}
}

func TestACorrectionNeedsAReasonAndARealTarget(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	req := IssueRequest{IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}}}

	if _, err := r.Correct(doc.Number, "   ", req, today()); err == nil {
		t.Error("a correction with no reason should be refused")
	}
	if _, err := r.Correct("INV-2026-9999", "typo", req, today()); err == nil {
		t.Error("correcting a document that does not exist should be refused")
	}
	if _, err := r.Correct(doc.Number, "first fix", req, today()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Correct(doc.Number, "second fix", req, today()); err == nil {
		t.Error("correcting an already-superseded document should point at the replacement instead")
	}
}

// ---------- the draft gate ----------

func TestAnUnconfirmedTaxRateMakesTheBillADraft(t *testing.T) {
	r := shopWithStock(t)
	r.Taxes = DefaultTaxRates() // nothing confirmed, nothing entered
	r.Taxes.Metal.BasisPoints = 300
	r.Taxes.Making.BasisPoints = 500

	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	if doc.Status != StatusDraft {
		t.Fatalf("status = %q, want draft", doc.Status)
	}
	if len(doc.DraftReasons) == 0 {
		t.Fatal("a draft must say why it is one")
	}
	printed := Render(doc, r.Shop)
	if !strings.Contains(printed, "DRAFT") {
		t.Error("a draft must print DRAFT on its face")
	}
	if !strings.Contains(printed, "GST on the goods value") {
		t.Errorf("a draft must name the unconfirmed rate:\n%s", printed)
	}

	// Confirming all three, and only that, makes a final invoice possible.
	r.Taxes = confirmedTaxes(300, 300, 1800)
	final := issueOne(t, r, LineRequest{Tag: "C-202"})
	if final.Status != StatusFinal {
		t.Errorf("with every rate confirmed the bill should be final, got %q: %v", final.Status, final.DraftReasons)
	}
	if strings.Contains(Render(final, r.Shop), "DRAFT") {
		t.Error("a final invoice must not print DRAFT")
	}
}

func TestARateThatIsNotUsedDoesNotBlockTheBill(t *testing.T) {
	// A shop that never charges separately for hallmarking should not be
	// blocked by the hallmarking rate.
	r := shopWithStock(t)
	taxes := DefaultTaxRates()
	taxes.Metal.BasisPoints, taxes.Metal.Confirmed = 300, true
	taxes.Making.BasisPoints, taxes.Making.Confirmed = 300, true
	r.Taxes = taxes

	doc := issueOne(t, r, LineRequest{Tag: "B-101"}) // no hallmarking charge
	if doc.Status != StatusFinal {
		t.Errorf("status = %q (%v); an unused rate should not block", doc.Status, doc.DraftReasons)
	}

	withCharge := issueOne(t, r, LineRequest{Tag: "C-202", HallmarkingPaise: 4500})
	if withCharge.Status != StatusDraft {
		t.Error("once a hallmarking charge is on the bill, its unconfirmed rate must block")
	}
}

func TestAnUnconfirmedSeededFinenessMakesTheBillADraft(t *testing.T) {
	r := shopWithStock(t)
	r.Purities = PurityBook{Grades: []Purity{{
		Code: "22K", Label: "22 carat gold", Metal: Gold, FinenessPerMille: 916,
		Basis: bisBasis, // seeded, never confirmed
	}}}
	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	if doc.Status != StatusDraft {
		t.Fatalf("status = %q, want draft while the fineness is still seeded", doc.Status)
	}
	joined := strings.Join(doc.DraftReasons, " | ")
	if !strings.Contains(joined, "fineness") {
		t.Errorf("the reason should name the fineness: %s", joined)
	}
}

// A shop whose file holds the old carat ÷ 24 seed takes the BIS figures with
// one action; a bill issued at 583/1000 before that keeps 583/1000.
func TestTakingTheBISSeedLeavesABillIssuedAtTheOldSeedUnchanged(t *testing.T) {
	r := shopWithStock(t)
	r.Purities = PurityBook{Grades: []Purity{
		{Code: "14K", Label: "14 carat gold", Metal: Gold, FinenessPerMille: 583, Basis: legacySeedBasis, Confirmed: true},
	}}
	if _, err := r.PutPiece(Piece{Tag: "R-14", Description: "Ring", PurityCode: "14K", GrossWeightMg: 10000}); err != nil {
		t.Fatal(err)
	}
	doc := issueOne(t, r, LineRequest{Tag: "R-14"})
	before, _ := json.Marshal(r.Documents)

	if changed := r.Purities.ApplySeedUpdates(); len(changed) != 2 { // 14K changed, 23K added
		t.Fatalf("changed = %v", changed)
	}
	after, _ := json.Marshal(r.Documents)
	if string(before) != string(after) {
		t.Error("taking the BIS seed changed an issued bill")
	}
	if doc.Lines[0].FinenessPerMille != 583 {
		t.Errorf("the issued line's fineness = %d, want the 583 it was billed at", doc.Lines[0].FinenessPerMille)
	}
	g, _ := r.Purities.Find("14K")
	if g.FinenessPerMille != 585 || g.Confirmed {
		t.Errorf("14K after update = %+v, want 585 and unconfirmed", g)
	}
}

// ---------- failures stay loud ----------

func TestBillingWithoutARateIsRefusedNotPricedAtNought(t *testing.T) {
	r := shopWithStock(t)
	r.Rates = RateBook{} // the owner has not entered the day's rate

	_, err := r.Issue(IssueRequest{IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}}}, today())
	if err == nil {
		t.Fatal("billing with no rate entered must be refused, never priced at nought")
	}
	if !strings.Contains(err.Error(), "rate") {
		t.Errorf("the refusal should say a rate is missing: %v", err)
	}
	if len(r.Documents) != 0 {
		t.Error("a refused bill must not be appended")
	}
}

func TestBillingAPieceWhosePurityGradeIsGoneIsRefused(t *testing.T) {
	r := shopWithStock(t)
	r.Purities.Remove("22K")
	_, err := r.Issue(IssueRequest{IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}}}, today())
	if err == nil {
		t.Fatal("a piece whose purity grade has been deleted must not be billed at nought fineness")
	}
}

func TestBillingAnUnknownTagIsRefused(t *testing.T) {
	r := shopWithStock(t)
	if _, err := r.Issue(IssueRequest{IssuedOn: today(), Lines: []LineRequest{{Tag: "NOPE"}}}, today()); err == nil {
		t.Error("an unknown tag must be refused")
	}
	if _, err := r.Issue(IssueRequest{IssuedOn: today(), Lines: nil}, today()); err == nil {
		t.Error("an empty bill must be refused")
	}
}

// ---------- the day book is replayed, never stored ----------

func TestTheDayBookIsDerivedAndExcludesSupersededDocuments(t *testing.T) {
	r := shopWithStock(t)
	first := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	second := issueOne(t, r, LineRequest{Tag: "C-202"})

	day := r.Day(today())
	if day.Documents != 2 {
		t.Fatalf("the day should have 2 documents, got %d", day.Documents)
	}
	want := first.Totals.TotalPaise + second.Totals.TotalPaise
	if day.Totals.TotalPaise != want {
		t.Errorf("the day's takings = %d, want %d", day.Totals.TotalPaise, want)
	}
	// One piece on the bill had no HUID recorded, and the day book says so.
	if day.PiecesNoHUID != 1 {
		t.Errorf("pieces with no HUID recorded = %d, want 1", day.PiecesNoHUID)
	}

	if _, err := r.Correct(first.Number, "wrong making charge", IssueRequest{
		IssuedOn: today(), Lines: []LineRequest{{Tag: "B-101"}},
	}, today()); err != nil {
		t.Fatal(err)
	}
	day = r.Day(today())
	if day.Superseded != 1 {
		t.Errorf("superseded = %d, want 1", day.Superseded)
	}
	if day.Documents != 2 {
		t.Errorf("after a correction the day still has 2 effective documents, got %d", day.Documents)
	}
	// The superseded original's total must be out of the takings.
	if day.Totals.TotalPaise == want {
		t.Error("a superseded document is still counted in the day's takings")
	}

	// Another day is empty, and says so by being empty rather than by
	// borrowing this day's figures.
	other := r.Day(MustParseDate("2026-12-14"))
	if other.Documents != 0 || other.Totals.TotalPaise != 0 {
		t.Errorf("another day should be empty: %+v", other)
	}
}

// ---------- the register survives a round trip ----------

func TestRegisterRoundTripsThroughJSON(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	loaded := New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		t.Fatal(err)
	}
	loaded.Normalise()

	back, ok := loaded.FindDocument(doc.Number)
	if !ok {
		t.Fatal("the document did not survive the round trip")
	}
	a, _ := json.Marshal(doc)
	b, _ := json.Marshal(back)
	if string(a) != string(b) {
		t.Errorf("the document changed across a save and load.\nwas: %s\nnow: %s", a, b)
	}
	if got := sumLines(back.Lines); got != back.Totals {
		t.Error("the totals no longer match the lines after a round trip")
	}
}

func TestNormaliseDropsAnUnusablePieceLoudly(t *testing.T) {
	r := shopWithStock(t)
	// Something a hand edit of the data file could produce: stones heavier
	// than the whole piece.
	r.Pieces = append(r.Pieces, Piece{Tag: "BAD", PurityCode: "22K", GrossWeightMg: 1000, StoneWeightMg: 5000})
	notes := r.Normalise()
	if len(notes) == 0 {
		t.Fatal("a dropped piece must be reported, not silently removed")
	}
	if _, ok := r.FindPiece("BAD"); ok {
		t.Error("an unusable piece should not stay on the register")
	}
	if !strings.Contains(strings.Join(notes, " "), "BAD") {
		t.Errorf("the note should name the piece: %v", notes)
	}
}
