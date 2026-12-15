package jewel

import (
	"strings"
	"testing"
)

// The seeded grades are nothing but the carat arithmetic, and the test says so
// in the same arithmetic.
func TestSeededGradesAreTheCaratArithmeticAndNothingElse(t *testing.T) {
	want := map[string]int32{
		"24K": 1000, // 24/24
		"22K": 916,  // 22/24 = 916.67, rounded down as the trade quotes it
		"20K": 833,  // 20/24
		"18K": 750,  // 18/24
		"14K": 583,  // 14/24 = 583.33
		"9K":  375,  // 9/24
	}
	book := PurityBook{Grades: SeedPurities()}
	for code, fineness := range want {
		grade, ok := book.Find(code)
		if !ok {
			t.Fatalf("%s is missing from the seed list", code)
		}
		if grade.FinenessPerMille != fineness {
			t.Errorf("%s fineness = %d, want %d (%s ÷ 24 × 1000)", code, grade.FinenessPerMille, fineness, code)
		}
		if grade.Confirmed {
			t.Errorf("%s ships confirmed; nothing this tool seeded may ship confirmed", code)
		}
		if !strings.Contains(grade.Basis, "confirm") {
			t.Errorf("%s must carry a basis telling the owner to confirm it: %q", code, grade.Basis)
		}
	}
	if _, ok := book.Find("925"); !ok {
		t.Error("sterling silver should be in the seed list")
	}
}

func TestNoSeededGradeAssertsAnythingAboutHallmarking(t *testing.T) {
	// The seed list is a price list, not a compliance list. Nothing in it may
	// say which grades may be hallmarked or sold.
	for _, g := range SeedPurities() {
		text := strings.ToLower(g.Basis + " " + g.Label)
		for _, forbidden := range []string{"hallmark", "bis", "permitted", "mandatory", "exempt"} {
			if strings.Contains(text, forbidden) {
				t.Errorf("grade %s says %q, which is regulation this tool cannot state: %q", g.Code, forbidden, text)
			}
		}
	}
}

func TestPurityValidationKeepsFinenessInsideParts(t *testing.T) {
	bad := []Purity{
		{Label: "no code", Metal: Gold, FinenessPerMille: 916},
		{Code: "22K", FinenessPerMille: 916},                // no metal
		{Code: "22K", Metal: Gold, FinenessPerMille: 0},     // nought
		{Code: "22K", Metal: Gold, FinenessPerMille: -1},    // negative
		{Code: "22K", Metal: Gold, FinenessPerMille: 1001},  // over a thousand parts
		{Code: "22K", Metal: Gold, FinenessPerMille: 91666}, // per hundred thousand by mistake
	}
	for _, p := range bad {
		if err := p.Validate(); err == nil {
			t.Errorf("%+v should have been refused", p)
		}
	}
	good := Purity{Code: "22K", Metal: Gold, FinenessPerMille: 916}
	if err := good.Validate(); err != nil {
		t.Errorf("a plain grade should validate: %v", err)
	}
}

func TestPutReplacesByCodeAndKeepsTheListSorted(t *testing.T) {
	book := PurityBook{}
	for _, g := range []Purity{
		{Code: "18K", Metal: Gold, FinenessPerMille: 750},
		{Code: "22K", Metal: Gold, FinenessPerMille: 916},
		{Code: "925", Metal: Silver, FinenessPerMille: 925},
	} {
		if _, err := book.Put(g); err != nil {
			t.Fatal(err)
		}
	}
	if len(book.Grades) != 3 {
		t.Fatalf("three grades expected, got %d", len(book.Grades))
	}
	// gold before silver, and within a metal the finer first
	if book.Grades[0].Code != "22K" || book.Grades[1].Code != "18K" || book.Grades[2].Code != "925" {
		t.Errorf("order is wrong: %v", codes(book.Grades))
	}

	// Editing by code replaces rather than duplicates, and the label follows.
	if _, err := book.Put(Purity{Code: "22k", Label: "Our 22", Metal: Gold, FinenessPerMille: 920}); err != nil {
		t.Fatal(err)
	}
	if len(book.Grades) != 3 {
		t.Errorf("editing by code should replace, got %d grades", len(book.Grades))
	}
	got, _ := book.Find("22K")
	if got.FinenessPerMille != 920 || got.Label != "Our 22" {
		t.Errorf("the edit did not take: %+v", got)
	}
}

func TestNormaliseDropsAGradeThatCannotBeUsedForArithmetic(t *testing.T) {
	book := PurityBook{Grades: []Purity{
		{Code: "22K", Metal: Gold, FinenessPerMille: 916},
		{Code: "BAD", Metal: Gold, FinenessPerMille: 0},
		{Code: "22K", Metal: Gold, FinenessPerMille: 500}, // duplicate code
	}}
	dropped := book.Normalise()
	if len(dropped) != 2 {
		t.Errorf("dropped = %v, want the unusable grade and the duplicate", dropped)
	}
	if len(book.Grades) != 1 {
		t.Errorf("one usable grade should remain, got %v", codes(book.Grades))
	}
	// The first of the duplicates wins, so a hand-edited file cannot silently
	// change the fineness a shop bills at.
	if book.Grades[0].FinenessPerMille != 916 {
		t.Errorf("the first grade should have won: %d", book.Grades[0].FinenessPerMille)
	}
}

func TestLabelFallsBackToTheCode(t *testing.T) {
	g := Purity{Code: "22K", Metal: Gold, FinenessPerMille: 916}.Normalise()
	if g.Label != "22K" {
		t.Errorf("an unlabelled grade should read as its code, got %q", g.Label)
	}
	if got := g.Describe(); got != "22K · 916/1000 fine" {
		t.Errorf("Describe() = %q", got)
	}
}

func TestConfirmAndRemove(t *testing.T) {
	book := PurityBook{Grades: SeedPurities()}
	if !book.Confirm("22K", true) {
		t.Fatal("confirming a grade that exists should work")
	}
	if g, _ := book.Find("22K"); !g.Confirmed {
		t.Error("the confirmation did not stick")
	}
	if book.Confirm("NOPE", true) {
		t.Error("confirming a grade that does not exist should report that")
	}
	if !book.Remove("9K") {
		t.Error("removing a grade that exists should work")
	}
	if _, ok := book.Find("9K"); ok {
		t.Error("the grade is still there")
	}
}

// ---------- the tax parameters ----------

func TestEveryTaxRateShipsAtNoughtAndUnconfirmed(t *testing.T) {
	// This tool ships no GST rate. A guessed rate on a tax invoice is worse
	// than no rate, because the invoice looks finished.
	rates := DefaultTaxRates()
	for _, r := range []TaxRate{rates.Metal, rates.Making, rates.Hallmarking} {
		if r.BasisPoints != 0 {
			t.Errorf("%s ships at %s%%; it must ship at nought", r.Label, r.Percent())
		}
		if r.Confirmed {
			t.Errorf("%s ships confirmed; nothing may ship confirmed", r.Label)
		}
		if !strings.Contains(r.Source, "check current rules") {
			t.Errorf("%s must be labelled for the owner to check: %q", r.Label, r.Source)
		}
	}
}

func TestUnconfirmedReportsOnlyTheRatesABillActuallyUses(t *testing.T) {
	rates := DefaultTaxRates()
	if got := rates.Unconfirmed(false, false); len(got) != 1 {
		t.Errorf("a bill with no making and no hallmarking needs only the goods rate: %v", got)
	}
	if got := rates.Unconfirmed(true, false); len(got) != 2 {
		t.Errorf("a bill with making needs two: %v", got)
	}
	if got := rates.Unconfirmed(true, true); len(got) != 3 {
		t.Errorf("a bill with both needs three: %v", got)
	}
	all := confirmedTaxes(300, 500, 1800)
	if got := all.Unconfirmed(true, true); len(got) != 0 {
		t.Errorf("with everything confirmed nothing should be reported: %v", got)
	}
}

func TestTaxRateValidationCatchesAPercentageTypedAsABasisPoint(t *testing.T) {
	if err := (TaxRate{Label: "x", BasisPoints: 10001}).Validate(); err == nil {
		t.Error("a rate over 100% should be refused")
	}
	if err := (TaxRate{Label: "x", BasisPoints: -1}).Validate(); err == nil {
		t.Error("a negative rate should be refused")
	}
	if err := (TaxRate{Label: "x", BasisPoints: 300}).Validate(); err != nil {
		t.Errorf("3%% should be fine: %v", err)
	}
}

func TestTaxRatePercentRendering(t *testing.T) {
	for bp, want := range map[int32]string{0: "0.00", 300: "3.00", 250: "2.50", 1800: "18.00", 25: "0.25"} {
		if got := (TaxRate{BasisPoints: bp}).Percent(); got != want {
			t.Errorf("%d bp rendered as %q, want %q", bp, got, want)
		}
	}
}

func TestNormaliseRestoresTheToolsOwnLabels(t *testing.T) {
	rates := DefaultTaxRates()
	rates.Metal.Label = "GST (definitely 3%, trust me)"
	back := rates.Normalise()
	if back.Metal.Label != DefaultTaxRates().Metal.Label {
		t.Errorf("the label is this tool's, not the owner's to rewrite: %q", back.Metal.Label)
	}
}

func codes(grades []Purity) []string {
	out := make([]string, 0, len(grades))
	for _, g := range grades {
		out = append(out, g.Code)
	}
	return out
}
