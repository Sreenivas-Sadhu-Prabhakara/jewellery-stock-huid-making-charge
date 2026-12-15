package jewel

import (
	"encoding/json"
	"strings"
	"testing"
)

// The pair that matters: the rate moves, stock revalues, bills do not.
func TestARateChangeRevaluesStockButNotIssuedInvoices(t *testing.T) {
	r := shopWithStock(t)
	r.ValuationBasis = BasisMetalRate

	doc := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	billFrozen, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	before := r.Valuation(today())

	// Gold goes up by a thousand rupees a gram the next day.
	if _, err := r.Rates.Put(Rate{
		Metal: Gold, PerGramFinePaise: 850000, EffectiveOn: MustParseDate("2026-12-16"),
	}); err != nil {
		t.Fatal(err)
	}
	after := r.Valuation(MustParseDate("2026-12-16"))

	if after.TotalPaise <= before.TotalPaise {
		t.Errorf("stock should revalue upwards: %d then %d", before.TotalPaise, after.TotalPaise)
	}
	// C-202 is 8.000 g net at 22K.
	//   at 7500/g fine: 750000 x 8000 x 916 / 1000000 = 5496000
	//   at 8500/g fine: 850000 x 8000 x 916 / 1000000 = 6228800
	if before.TotalPaise != 5496000 {
		t.Errorf("stock at the old rate = %d, want 5496000", before.TotalPaise)
	}
	if after.TotalPaise != 6228800 {
		t.Errorf("stock at the new rate = %d, want 6228800", after.TotalPaise)
	}

	billNow, _ := r.FindDocument(doc.Number)
	again, err := json.Marshal(billNow)
	if err != nil {
		t.Fatal(err)
	}
	if string(billFrozen) != string(again) {
		t.Error("the issued invoice moved with the rate; it must not")
	}
}

func TestTheBasisIsStatedOnEveryValuationAndNeverMixed(t *testing.T) {
	r := shopWithStock(t)

	r.ValuationBasis = BasisMetalRate
	atRate := r.Valuation(today())
	if atRate.Basis != BasisMetalRate || !strings.Contains(atRate.BasisNote, "METAL RATE") {
		t.Errorf("the metal-rate basis must be stated on the face of it: %+v", atRate.BasisNote)
	}
	if atRate.Pieces[0].RateUsed != fineGoldRate {
		t.Error("a metal-rate valuation must show the rate it used")
	}

	r.ValuationBasis = BasisCost
	atCost := r.Valuation(today())
	if atCost.Basis != BasisCost || !strings.Contains(atCost.BasisNote, "COST") {
		t.Errorf("the cost basis must be stated on the face of it: %q", atCost.BasisNote)
	}
	// B-101 cost Rs 65,000.00 and C-202 Rs 48,000.00; nothing is sold yet.
	if atCost.TotalPaise != 11300000 {
		t.Errorf("cost basis total = %d, want 11300000", atCost.TotalPaise)
	}
	// The same stock on the metal rate: 7007400 + 5496000.
	if atRate.TotalPaise != 12503400 {
		t.Errorf("metal-rate total = %d, want 12503400", atRate.TotalPaise)
	}
	if atCost.Pieces[0].RateUsed != 0 {
		t.Error("a cost valuation must not quote a metal rate; that would be mixing the bases")
	}
	// The two bases must disagree here, which is the whole reason for saying
	// which one you are looking at.
	if atCost.TotalPaise == atRate.TotalPaise {
		t.Error("this fixture was meant to give different figures on the two bases")
	}
}

// Trap 11: a piece that cannot be valued is named, never counted as nought.
func TestAPieceThatCannotBeValuedIsNamedNotCountedAsNought(t *testing.T) {
	r := shopWithStock(t)
	r.ValuationBasis = BasisCost
	if _, err := r.PutPiece(Piece{Tag: "N-404", Description: "Nose pin", PurityCode: "22K", GrossWeightMg: 900}); err != nil {
		t.Fatal(err)
	} // no cost recorded

	v := r.Valuation(today())
	if len(v.NotValued) == 0 {
		t.Fatal("a piece with no cost on the cost basis must be reported, not counted as nought")
	}
	if !strings.Contains(strings.Join(v.NotValued, " "), "N-404") {
		t.Errorf("the report must name the piece: %v", v.NotValued)
	}
	for _, p := range v.Pieces {
		if p.Tag == "N-404" {
			t.Error("an unvaluable piece must be out of the totals, not in them at nought")
		}
	}

	// And on the metal-rate basis, a metal with no rate does the same.
	r.ValuationBasis = BasisMetalRate
	r.Rates = RateBook{}
	v = r.Valuation(today())
	if v.CountValued != 0 || v.TotalPaise != 0 {
		t.Error("with no rate at all nothing should be valued")
	}
	if len(v.NotValued) == 0 {
		t.Fatal("with no rate entered every piece must be named as not valued")
	}
	if !strings.Contains(strings.Join(v.NotValued, " "), "not valued at nought") {
		t.Errorf("the report must say it is not a valuation of nought: %v", v.NotValued)
	}
}

func TestSoldPiecesLeaveStockAndAreCounted(t *testing.T) {
	r := shopWithStock(t)
	r.ValuationBasis = BasisMetalRate
	before := r.Valuation(today())
	issueOne(t, r, LineRequest{Tag: "B-101"})
	after := r.Valuation(today())

	if after.SoldExcluded != 1 {
		t.Errorf("sold pieces excluded = %d, want 1", after.SoldExcluded)
	}
	if after.CountValued != before.CountValued-1 {
		t.Errorf("a sold piece should leave stock: %d then %d", before.CountValued, after.CountValued)
	}
	if after.TotalPaise >= before.TotalPaise {
		t.Error("the sold piece's value should have gone out of stock")
	}
}

func TestParseValuationBasisRefusesWhatItDoesNotKnow(t *testing.T) {
	// Trap: an <option> label arriving as its own value.
	for _, bad := range []string{"— choose a basis —", "Cost", "market", "today's rate", ""} {
		if _, err := ParseValuationBasis(bad); err == nil {
			t.Errorf("ParseValuationBasis(%q) should have been refused", bad)
		}
	}
	for in, want := range map[string]ValuationBasis{"cost": BasisCost, "metal-rate": BasisMetalRate} {
		got, err := ParseValuationBasis(in)
		if err != nil || got != want {
			t.Errorf("ParseValuationBasis(%q) = %q, %v", in, got, err)
		}
	}
}

// ---------- the HUID board ----------

func TestTheHUIDBoardSortsIntoTheThreeRecordedStates(t *testing.T) {
	r := shopWithStock(t)
	for _, p := range []Piece{
		{Tag: "M-1", PurityCode: "22K", GrossWeightMg: 2000, HUID: "AB12"},   // malformed
		{Tag: "D-1", PurityCode: "22K", GrossWeightMg: 2000, HUID: "AB1234"}, // duplicate of B-101
	} {
		if _, err := r.PutPiece(p); err != nil {
			t.Fatal(err)
		}
	}

	board := r.HUIDs()
	if len(board.Recorded) != 2 {
		t.Errorf("recorded = %d, want 2", len(board.Recorded))
	}
	if len(board.NotRecorded) != 1 || board.NotRecorded[0].Tag != "C-202" {
		t.Errorf("not recorded = %+v, want just C-202", board.NotRecorded)
	}
	if len(board.Malformed) != 1 || board.Malformed[0].Tag != "M-1" {
		t.Errorf("malformed = %+v, want just M-1", board.Malformed)
	}
	if len(board.Duplicates) != 1 || !strings.Contains(board.Duplicates[0], "AB1234") {
		t.Errorf("a HUID against two pieces must be surfaced: %v", board.Duplicates)
	}
	if board.Note != HUIDNote {
		t.Error("the board must carry the note that says what it does and does not know")
	}
}
