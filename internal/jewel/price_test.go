package jewel

import (
	"strings"
	"testing"
)

// The numbers in this file were worked out by hand with a pencil, the way the
// customer at the counter would, and then written down. If the code disagrees
// with the pencil, the code is wrong.
//
//	fine gold rate   Rs 7,500.00 a gram of fine metal   = 750000 paise
//	22K fineness     916/1000
//	so 22K per gram  750000 x 916 / 1000 = 687000 paise  = Rs 6,870.00
//	gross            12.500 g = 12500 mg
//	stones off       2.300 g  = 2300 mg
//	net              10.200 g = 10200 mg
//	metal value      750000 x 10200 x 916 / 1000000 = 7007400 paise = Rs 70,074.00
//	cross-check      Rs 6,870.00 x 10.2 g            = Rs 70,074.00

const (
	fineGoldRate = Paise(750000) // Rs 7,500.00 per gram of fine gold
	gross22K     = Milligrams(12500)
	stones22K    = Milligrams(2300)
	net22K       = Milligrams(10200)
)

func purity22K() Purity {
	return Purity{Code: "22K", Label: "22 carat gold", Metal: Gold, FinenessPerMille: 916, Confirmed: true}
}

func rateToday() Rate {
	return Rate{
		Metal: Gold, PerGramFinePaise: fineGoldRate,
		EffectiveOn: MustParseDate("2026-12-15"), Source: "association board",
	}
}

func bangle() Piece {
	return Piece{
		Tag: "B-101", Description: "Plain bangle", PurityCode: "22K",
		GrossWeightMg: gross22K, StoneWeightMg: stones22K, StoneNote: "kundan stones",
		HUID: "AB1234",
	}
}

func confirmedTaxes(goodsBp, makingBp, hallmarkBp int32) TaxRates {
	t := DefaultTaxRates()
	t.Metal.BasisPoints, t.Metal.Confirmed = goodsBp, true
	t.Making.BasisPoints, t.Making.Confirmed = makingBp, true
	t.Hallmarking.BasisPoints, t.Hallmarking.Confirmed = hallmarkBp, true
	return t
}

func TestRateAtPurityIsRateTimesFineness(t *testing.T) {
	r := rateToday()
	if got := r.AtPurity(916); got != 687000 {
		t.Errorf("22K per gram = %d paise, want 687000 (Rs 6,870.00)", got)
	}
	if got := r.AtPurity(1000); got != fineGoldRate {
		t.Errorf("1000/1000 fine should be the rate itself, got %d", got)
	}
	if got := r.AtPurity(750); got != 562500 {
		t.Errorf("18K (750/1000) per gram = %d paise, want 562500", got)
	}
}

// The core: gross weight, stones deducted, net weight priced at rate x fineness.
func TestNetWeightIsGrossLessStonesAndDrivesTheValue(t *testing.T) {
	piece := bangle()
	if got := piece.NetWeightMg(); got != net22K {
		t.Fatalf("net weight = %d mg, want %d mg (12.500 g less 2.300 g)", got, net22K)
	}

	line, err := priceLine(piece, purity22K(), rateToday(), Making{Basis: MakingNone}, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if line.GrossWeightMg != gross22K || line.StoneWeightMg != stones22K || line.NetWeightMg != net22K {
		t.Errorf("the three weights must all be on the line: %+v", line)
	}
	if line.MetalValuePaise != 7007400 {
		t.Errorf("metal value = %d paise (Rs %s), want 7007400 (Rs 70,074.00)",
			line.MetalValuePaise, line.MetalValuePaise.Rupees())
	}
	// The gross weight must not be what gets priced. 12.5 g at 22K would be
	// Rs 85,875.00, and billing that is exactly the misquote this tool exists
	// to stop.
	if line.MetalValuePaise == Paise(divRound(int64(fineGoldRate)*int64(gross22K)*916, 1_000_000)) {
		t.Error("the gross weight was priced instead of the net weight")
	}
}

// A purity the owner defines, not one this tool shipped.
func TestAnOwnerDefinedPurityPricesFromItsOwnFineness(t *testing.T) {
	// A shop that bills its 22K at 920 rather than 916, because that is what
	// its own hallmarking centre marks.
	own := Purity{Code: "22K-SHOP", Label: "22 carat, shop standard", Metal: Gold, FinenessPerMille: 920, Confirmed: true}
	piece := bangle()
	piece.PurityCode = own.Code

	line, err := priceLine(piece, own, rateToday(), Making{Basis: MakingNone}, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	// 750000 x 10200 x 920 / 1000000 = 7038000
	if line.MetalValuePaise != 7038000 {
		t.Errorf("metal value at 920/1000 = %d paise, want 7038000", line.MetalValuePaise)
	}
	if line.FinenessPerMille != 920 {
		t.Errorf("the line must carry the fineness it was billed at, got %d", line.FinenessPerMille)
	}
}

func TestMakingChargePerGram(t *testing.T) {
	// Rs 500.00 a gram on 10.200 g charged = Rs 5,100.00
	line, err := priceLine(bangle(), purity22K(), rateToday(),
		Making{Basis: MakingPerGram, PerGramPaise: 50000}, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if line.MakingPaise != 510000 {
		t.Errorf("per-gram making = %d paise, want 510000 (Rs 5,100.00)", line.MakingPaise)
	}
	if line.MakingBasis != MakingPerGram || line.MakingFlat != 0 {
		t.Errorf("a per-gram line must say per-gram and carry no flat amount: %+v", line)
	}
}

func TestMakingChargeFlatIsTheSameWhateverTheWeight(t *testing.T) {
	light, heavy := bangle(), bangle()
	heavy.GrossWeightMg = 40000

	flat := Making{Basis: MakingFlat, FlatPaise: 120000} // Rs 1,200.00
	a, err := priceLine(light, purity22K(), rateToday(), flat, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	b, err := priceLine(heavy, purity22K(), rateToday(), flat, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if a.MakingPaise != 120000 || b.MakingPaise != 120000 {
		t.Errorf("a flat charge must not move with the weight: %d and %d", a.MakingPaise, b.MakingPaise)
	}
	if a.MakingPerGram != 0 || b.MakingPerGram != 0 {
		t.Error("a flat line must carry no per-gram rate")
	}
	if a.MetalValuePaise == b.MetalValuePaise {
		t.Error("the metal value should still follow the weight")
	}
}

// The two bases are never conflated: a line is one or the other, and a
// Making that carries both figures is refused before it can be billed.
func TestTheTwoMakingBasesAreNeverConflated(t *testing.T) {
	bad := []Making{
		{Basis: MakingPerGram, PerGramPaise: 50000, FlatPaise: 120000},
		{Basis: MakingFlat, FlatPaise: 120000, PerGramPaise: 50000},
		{Basis: MakingNone, FlatPaise: 120000},
		{Basis: "both"},
	}
	for _, m := range bad {
		if err := m.Validate(); err == nil {
			t.Errorf("%+v should have been refused", m)
		}
	}
	for _, m := range []Making{
		{Basis: MakingPerGram, PerGramPaise: 50000},
		{Basis: MakingFlat, FlatPaise: 120000},
		{Basis: MakingNone},
	} {
		if err := m.Validate(); err != nil {
			t.Errorf("%+v should be fine: %v", m, err)
		}
	}
}

func TestParseMakingBasisRefusesWhatItDoesNotKnow(t *testing.T) {
	// Trap: an <option> with no value submits its label. The server refuses an
	// unknown basis rather than guessing one.
	for _, bad := range []string{"per gram", "— choose a basis —", "Per-Gram charge", "flat rate"} {
		if _, err := ParseMakingBasis(bad); err == nil {
			t.Errorf("ParseMakingBasis(%q) should have been refused", bad)
		}
	}
	for in, want := range map[string]MakingBasis{
		"per-gram": MakingPerGram, "PER-GRAM": MakingPerGram,
		"flat": MakingFlat, "none": MakingNone, "": MakingNone,
	} {
		got, err := ParseMakingBasis(in)
		if err != nil || got != want {
			t.Errorf("ParseMakingBasis(%q) = %q, %v", in, got, err)
		}
	}
}

func TestWastageAddsMetalWeightPricedAtTheMetalRate(t *testing.T) {
	// 3% of 10.200 g = 0.306 g, so 10.506 g is charged.
	// 750000 x 10506 x 916 / 1000000 = 7217622 paise = Rs 72,176.22
	line, err := priceLine(bangle(), purity22K(), rateToday(),
		Making{Basis: MakingPerGram, PerGramPaise: 50000}, 300, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if line.WastageWeightMg != 306 {
		t.Errorf("wastage weight = %d mg, want 306 mg", line.WastageWeightMg)
	}
	if line.ChargedWeightMg != 10506 {
		t.Errorf("charged weight = %d mg, want 10506 mg", line.ChargedWeightMg)
	}
	if line.MetalValuePaise != 7217622 {
		t.Errorf("metal value with wastage = %d paise, want 7217622", line.MetalValuePaise)
	}
	// Making follows the same charged weight, and the bill says so.
	if line.MakingPaise != 525300 {
		t.Errorf("making on the charged weight = %d paise, want 525300", line.MakingPaise)
	}
	// Wastage is weight, not a charge: it must never appear as making.
	if line.NetWeightMg+line.WastageWeightMg != line.ChargedWeightMg {
		t.Error("net plus wastage must equal the charged weight")
	}
}

func TestWastageIsCapped(t *testing.T) {
	if err := checkWastage(MaxWastageBp + 1); err == nil {
		t.Error("absurd wastage should be refused")
	}
	if err := checkWastage(-1); err == nil {
		t.Error("negative wastage should be refused")
	}
}

// The whole line, every component, against the pencil.
func TestAWholeLineAddsUpExactly(t *testing.T) {
	piece := bangle()
	piece.StoneValuePaise = 200000 // Rs 2,000.00 of stones

	line, err := priceLine(piece, purity22K(), rateToday(),
		Making{Basis: MakingPerGram, PerGramPaise: 50000}, 0,
		4500, // Rs 45.00 hallmarking charge; its 18% below is an arbitrary test figure, not a rate this tool asserts
		confirmedTaxes(300, 300, 1800))
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]Paise{
		"metal":       7007400, // 750000 x 10200 x 916 / 1000000
		"stones":      200000,
		"goods":       7207400, // metal + stones
		"making":      510000,  // 50000 x 10200 / 1000
		"hallmark":    4500,
		"goodsGST":    216222, // 7207400 x 300 / 10000
		"makingGST":   15300,  // 510000 x 300 / 10000: on an own sale making carries the same 3% as the goods
		"hallmarkGST": 810,    // 4500 x 1800 / 10000
		"totalGST":    232332,
		"total":       7954232,
	}
	got := map[string]Paise{
		"metal": line.MetalValuePaise, "stones": line.StoneValuePaise, "goods": line.GoodsValuePaise,
		"making": line.MakingPaise, "hallmark": line.HallmarkPaise,
		"goodsGST": line.GoodsGST, "makingGST": line.MakingGST, "hallmarkGST": line.HallmarkGST,
		"totalGST": line.TotalGST, "total": line.LineTotal,
	}
	for key, w := range want {
		if got[key] != w {
			t.Errorf("%s = %d paise (Rs %s), want %d", key, got[key], got[key].Rupees(), w)
		}
	}

	// And the components must add to the total with nothing left over.
	sum := line.GoodsValuePaise + line.MakingPaise + line.HallmarkPaise + line.TotalGST
	if sum != line.LineTotal {
		t.Errorf("components sum to %d but the line total is %d", sum, line.LineTotal)
	}
}

func TestEveryLineCarriesItsOwnDerivation(t *testing.T) {
	piece := bangle()
	line, err := priceLine(piece, purity22K(), rateToday(),
		Making{Basis: MakingPerGram, PerGramPaise: 50000}, 300, 4500, confirmedTaxes(300, 300, 1800))
	if err != nil {
		t.Fatal(err)
	}
	steps := line.Derivation()
	// The customer must be able to see every input: the weights, the
	// deduction, the wastage, the fineness, the rate, the making basis and
	// each tax.
	mustMention := []string{"gross", "net", "wastage", "fine", "per gram", "making", "GST on goods", "GST on making", "line total"}
	joined := ""
	for _, s := range steps {
		joined += s + "\n"
	}
	for _, want := range mustMention {
		if !strings.Contains(joined, want) {
			t.Errorf("the derivation never mentions %q:\n%s", want, joined)
		}
	}
}

func TestAnUnconfirmedRateIsMarkedInTheDerivation(t *testing.T) {
	taxes := DefaultTaxRates()
	taxes.Metal.BasisPoints = 300 // entered but never confirmed
	line, err := priceLine(bangle(), purity22K(), rateToday(), Making{Basis: MakingNone}, 0, 0, taxes)
	if err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, s := range line.Derivation() {
		joined += s + "\n"
	}
	if !strings.Contains(joined, "RATE NOT CONFIRMED") {
		t.Errorf("an unconfirmed rate must be marked on the line itself:\n%s", joined)
	}
}

func TestAPieceWithNothingLeftToBillIsRefused(t *testing.T) {
	piece := bangle()
	piece.StoneWeightMg = piece.GrossWeightMg // all stone, no metal, no stone value
	piece.StoneValuePaise = 0
	if _, err := priceLine(piece, purity22K(), rateToday(), Making{Basis: MakingNone}, 0, 0, DefaultTaxRates()); err == nil {
		t.Error("a piece with no metal and no stone value should be refused loudly, not billed at nought")
	}
}

func TestTheBiggestPossibleLineStaysInsideInt64(t *testing.T) {
	// The caps in money.go exist so the one multiplication cannot overflow.
	// 1e8 paise x 1e6 mg x 1000 per mille = 1e17, well inside int64.
	piece := Piece{Tag: "MAX", PurityCode: "24K", GrossWeightMg: MaxWeight}
	purity := Purity{Code: "24K", Metal: Gold, FinenessPerMille: 1000}
	rate := Rate{Metal: Gold, PerGramFinePaise: MaxRate, EffectiveOn: MustParseDate("2026-12-15")}
	line, err := priceLine(piece, purity, rate, Making{Basis: MakingNone}, 0, 0, confirmedTaxes(0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	if line.MetalValuePaise <= 0 {
		t.Fatalf("the largest line this tool allows overflowed: %d", line.MetalValuePaise)
	}
	// 100000000 x 1000000 x 1000 / 1000000 = 100000000000 paise
	if line.MetalValuePaise != 100_000_000_000 {
		t.Errorf("metal value = %d, want 100000000000", line.MetalValuePaise)
	}
}

// ---------- the rate book ----------

func TestRateBookAnswersForTheDayOrEarlier(t *testing.T) {
	var book RateBook
	for _, r := range []Rate{
		{Metal: Gold, PerGramFinePaise: 700000, EffectiveOn: MustParseDate("2026-12-10")},
		{Metal: Gold, PerGramFinePaise: 750000, EffectiveOn: MustParseDate("2026-12-15")},
		{Metal: Silver, PerGramFinePaise: 9500, EffectiveOn: MustParseDate("2026-12-15")},
	} {
		if _, err := book.Put(r); err != nil {
			t.Fatal(err)
		}
	}

	got, ok := book.On(Gold, MustParseDate("2026-12-14"))
	if !ok || got.PerGramFinePaise != 700000 {
		t.Errorf("on the 14th the rate should still be the 10th's 700000, got %d (ok=%v)", got.PerGramFinePaise, ok)
	}
	got, ok = book.On(Gold, MustParseDate("2026-12-15"))
	if !ok || got.PerGramFinePaise != 750000 {
		t.Errorf("on the 15th = %d, want 750000", got.PerGramFinePaise)
	}
	got, ok = book.On(Gold, MustParseDate("2027-03-01"))
	if !ok || got.PerGramFinePaise != 750000 {
		t.Errorf("later than the last rate should carry it forward, got %d", got.PerGramFinePaise)
	}

	// A day before any rate must FAIL, not price at nought.
	if _, ok := book.On(Gold, MustParseDate("2026-12-09")); ok {
		t.Error("a day before any rate must report that there is no rate, not return nought")
	}
	if _, ok := book.On(Metal("platinum"), MustParseDate("2026-12-15")); ok {
		t.Error("a metal with no rate must report that there is no rate")
	}
}

func TestRateForTheSameDayIsCorrectedNotDuplicated(t *testing.T) {
	var book RateBook
	day := MustParseDate("2026-12-15")
	if _, err := book.Put(Rate{Metal: Gold, PerGramFinePaise: 740000, EffectiveOn: day}); err != nil {
		t.Fatal(err)
	}
	if _, err := book.Put(Rate{Metal: Gold, PerGramFinePaise: 750000, EffectiveOn: day}); err != nil {
		t.Fatal(err)
	}
	if len(book.Rates) != 1 {
		t.Fatalf("today's rate typed twice should correct today, not make two: %d entries", len(book.Rates))
	}
	if book.Rates[0].PerGramFinePaise != 750000 {
		t.Errorf("the corrected rate should stand, got %d", book.Rates[0].PerGramFinePaise)
	}
}

func TestRateValidation(t *testing.T) {
	day := MustParseDate("2026-12-15")
	bad := []Rate{
		{PerGramFinePaise: 750000, EffectiveOn: day},                   // no metal
		{Metal: Gold, EffectiveOn: day},                                // nought
		{Metal: Gold, PerGramFinePaise: -1, EffectiveOn: day},          // negative
		{Metal: Gold, PerGramFinePaise: MaxRate + 1, EffectiveOn: day}, // per kilogram by mistake
		{Metal: Gold, PerGramFinePaise: 750000},                        // no date
	}
	for _, r := range bad {
		if err := r.Validate(); err == nil {
			t.Errorf("%+v should have been refused", r)
		}
	}
}
