package jewel

import "testing"

// divRound is the single division every amount in this tool passes through, so
// its rounding is tested directly and exhaustively around the boundary rather
// than inferred from a bill.
func TestDivRoundIsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		num, den, want int64
	}{
		{0, 2, 0},
		{1, 2, 1},   // exactly half rounds up
		{3, 2, 2},   // exactly half rounds up
		{5, 2, 3},   // exactly half rounds up
		{4, 2, 2},   // exact
		{2, 3, 1},   // .666 up
		{1, 3, 0},   // .333 down
		{-1, 2, -1}, // half away from zero, not towards it
		{-3, 2, -2},
		{-2, 3, -1},
		{-1, 3, 0},
		{1_000_000, 1_000_000, 1},
		{1_499_999, 1_000_000, 1},
		{1_500_000, 1_000_000, 2},
	}
	for _, c := range cases {
		if got := divRound(c.num, c.den); got != c.want {
			t.Errorf("divRound(%d, %d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

func TestDivRoundRefusesABadDivisor(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("dividing by nought should panic rather than return a number")
		}
	}()
	divRound(1, 0)
}

func TestParseRupeesIsExact(t *testing.T) {
	cases := []struct {
		in   string
		want Paise
	}{
		{"", 0},
		{"0", 0},
		{"1", 100},
		{"1.5", 150},
		{"1.50", 150},
		{"1.05", 105},
		{"0.07", 7}, // the value a binary float cannot hold
		{"1,250.50", 125050},
		{" 7500 ", 750000},
		{"-25.25", -2525},
		{"+3", 300},
		{"65432.10", 6543210},
	}
	for _, c := range cases {
		got, err := ParseRupees(c.in)
		if err != nil {
			t.Fatalf("ParseRupees(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseRupees(%q) = %d paise, want %d", c.in, got, c.want)
		}
	}
}

func TestParseRupeesRefusesAThirdDecimal(t *testing.T) {
	// Silently dropping a digit on a gold bill is the error this package
	// exists to prevent, so a third decimal is refused rather than truncated.
	for _, bad := range []string{"1.234", "0.001", "99.999"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) should have been refused", bad)
		}
	}
}

func TestParseRupeesRefusesRubbish(t *testing.T) {
	for _, bad := range []string{"abc", "1.2.3", "12a", "₹500", "--5", "1e3"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) should have been refused", bad)
		}
	}
}

func TestParseGramsIsExactToTheMilligram(t *testing.T) {
	cases := []struct {
		in   string
		want Milligrams
	}{
		{"10.235", 10235},
		{"10.2", 10200},
		{"10", 10000},
		{"0.005", 5},
		{"", 0},
	}
	for _, c := range cases {
		got, err := ParseGrams(c.in)
		if err != nil {
			t.Fatalf("ParseGrams(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParseGrams(%q) = %d mg, want %d", c.in, got, c.want)
		}
	}
	if _, err := ParseGrams("10.2355"); err == nil {
		t.Error("a fourth decimal place of a gram should be refused, not truncated")
	}
}

func TestParsePercentKeepsTwoDecimalsAsBasisPoints(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"3", 300},
		{"2.5", 250},
		{"0.25", 25},
		{"18", 1800},
		{"", 0},
	}
	for _, c := range cases {
		got, err := ParsePercent(c.in)
		if err != nil {
			t.Fatalf("ParsePercent(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("ParsePercent(%q) = %d bp, want %d", c.in, got, c.want)
		}
	}
}

func TestFormatting(t *testing.T) {
	if got := Paise(7007400).Rupees(); got != "70074.00" {
		t.Errorf("Rupees() = %q", got)
	}
	if got := Paise(5).Rupees(); got != "0.05" {
		t.Errorf("Rupees() = %q", got)
	}
	if got := Paise(-2525).Rupees(); got != "-25.25" {
		t.Errorf("Rupees() = %q", got)
	}
	if got := Milligrams(10235).Grams(); got != "10.235" {
		t.Errorf("Grams() = %q", got)
	}
	if got := Milligrams(5).Grams(); got != "0.005" {
		t.Errorf("Grams() = %q", got)
	}
}

func TestRoundTripThroughRupeesAndBack(t *testing.T) {
	// Every amount this tool can hold must survive being printed and read
	// back, which a float would not guarantee.
	for _, p := range []Paise{0, 1, 7, 99, 100, 12345, 7007400, 123456789} {
		back, err := ParseRupees(p.Rupees())
		if err != nil {
			t.Fatalf("%d paise printed as %q did not parse: %v", p, p.Rupees(), err)
		}
		if back != p {
			t.Errorf("%d paise printed as %q read back as %d", p, p.Rupees(), back)
		}
	}
}

func TestCapsRefuseASlippedDecimalPoint(t *testing.T) {
	if err := checkWeight(MaxWeight+1, "gross"); err == nil {
		t.Error("a weight over a kilogram for one piece should be refused")
	}
	if err := checkWeight(-1, "gross"); err == nil {
		t.Error("a negative weight should be refused")
	}
	if err := checkAmount(-1, "cost"); err == nil {
		t.Error("a negative amount should be refused")
	}
	if err := checkAmount(MaxAmount+1, "cost"); err == nil {
		t.Error("an absurd amount should be refused")
	}
}
