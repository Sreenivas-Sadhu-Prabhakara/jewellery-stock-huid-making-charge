// Package jewel is the whole of this tool's reasoning: weights, purity, the
// day's metal rate, what a piece is worth, what a bill comes to, and the
// append-only register the bills live in. It knows nothing about HTTP or about
// files.
package jewel

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Paise is an amount of money in whole paise — one hundredth of a rupee. Every
// amount in this tool is an integer number of paise and nothing else.
//
// A gold bill is the one place a rounding error is impossible to hide: the
// customer has a calculator, the weight is on the counter scale in front of
// them, and the rate was in the newspaper. A binary float cannot represent
// ₹0.10 exactly, so a float total is a total that drifts. There is no
// float64 anywhere in this package.
type Paise int64

// Milligrams is a weight in whole milligrams. Jewellery scales read to three
// decimal places of a gram — 10.235 g — which is exactly a whole number of
// milligrams, so milligrams are the natural integer unit and nothing is lost.
type Milligrams int64

// MilligramsPerGram is the mg→g scale, used as part of the single divisor in
// every valuation.
const MilligramsPerGram = 1000

// FinenessPerMille is the fineness denominator: fineness is stated in parts per
// thousand, so 916 means 916 parts metal in 1000 parts alloy.
const FinenessPerMille = 1000

// BasisPoints is the denominator for a rate given in basis points — 250 bp is
// 2.5 per cent. GST rates and wastage are both stored this way so that a rate
// with one decimal place stays an exact integer.
const BasisPoints = 10000

// Sanity caps. They exist so that a slipped decimal point or a pasted document
// is refused at the form rather than producing a nonsense bill or a data file
// that fills the disk.
const (
	// MaxWeight is one kilogram in milligrams. A single piece of jewellery
	// heavier than this is a typo, not a bangle.
	MaxWeight Milligrams = 1_000_000
	// MaxRate is ₹10,00,000 a gram in paise. Far above any metal price and
	// low enough that a rate typed in paise-per-kilogram is caught.
	MaxRate Paise = 100_000_000
	// MaxAmount is ₹100 crore in paise, the ceiling on any single amount.
	MaxAmount Paise = 1_000_000_000_000
	// MaxTextLen caps every free-text field the owner types.
	MaxTextLen = 300
	// MaxPieces caps the stock register.
	MaxPieces = 20000
	// MaxInvoices caps the invoice register.
	MaxInvoices = 50000
	// MaxLines caps the lines on one invoice.
	MaxLines = 200
)

// ---------- rounding ----------

// RoundingMode names how a division that does not come out exactly is
// resolved. The mode is stated on every amount this tool derives, printed on
// the invoice, and never varies within one bill.
type RoundingMode string

// HalfUp is the only mode this tool implements: a remainder of exactly half a
// paisa rounds away from zero, which is what a shop counter does and what a
// customer checking the bill by hand will reproduce. It is applied once per
// invoice line, never to a running total, so the lines always sum to the total
// exactly.
const HalfUp RoundingMode = "half-up to the nearest paisa"

// divRound divides numerator by divisor and rounds half away from zero. Both
// are int64 so there is no floating point anywhere in the path from a weight on
// the scale to an amount on the bill.
//
// It panics on a zero or negative divisor, which would be a bug in this package
// rather than bad input: every divisor here is a positive constant or a
// validated fineness.
func divRound(numerator, divisor int64) int64 {
	if divisor <= 0 {
		panic("jewel: divRound needs a positive divisor")
	}
	if numerator >= 0 {
		return (numerator + divisor/2) / divisor
	}
	return -((-numerator + divisor/2) / divisor)
}

// ---------- formatting and parsing ----------

// Rupees renders an amount as a plain decimal with two places — 125000 paise
// becomes "1250.00". No symbol, no grouping: the interface adds those.
func (p Paise) Rupees() string {
	sign := ""
	v := int64(p)
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Grams renders a weight as a decimal with three places — 10235 mg becomes
// "10.235". Three places is what a jewellery scale shows.
func (m Milligrams) Grams() string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%03d", sign, v/MilligramsPerGram, v%MilligramsPerGram)
}

// ParseRupees reads an amount written in rupees — "1250", "1250.5", "1250.50",
// "1,250.50" — into exact paise. It refuses more than two decimal places
// rather than silently dropping the third, because a dropped digit on a gold
// bill is the error this whole package exists to prevent.
func ParseRupees(raw string) (Paise, error) {
	units, err := parseDecimal(raw, 2, "an amount in rupees")
	return Paise(units), err
}

// ParseGrams reads a weight written in grams — "10.235" — into exact
// milligrams, refusing a fourth decimal place.
func ParseGrams(raw string) (Milligrams, error) {
	units, err := parseDecimal(raw, 3, "a weight in grams")
	return Milligrams(units), err
}

// ParsePercent reads a percentage — "3", "2.5", "0.25" — into basis points,
// refusing more than two decimal places (one hundredth of a per cent is
// already finer than any rate anybody quotes).
func ParsePercent(raw string) (int64, error) {
	return parseDecimal(raw, 2, "a percentage")
}

// parseDecimal turns a human decimal string into an integer scaled by
// 10^places. It is deliberately hand-written rather than going via a float: a
// float parse of "0.07" is already wrong before any arithmetic happens.
func parseDecimal(raw string, places int, what string) (int64, error) {
	text := strings.TrimSpace(raw)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, nil
	}

	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	if text == "" {
		return 0, fmt.Errorf("%q is not %s", raw, what)
	}

	whole, fraction, hasDot := strings.Cut(text, ".")
	if whole == "" {
		whole = "0"
	}
	if hasDot && len(fraction) > places {
		return 0, fmt.Errorf("%q has more than %d decimal places; this tool keeps %s to exactly %d",
			raw, places, what, places)
	}
	if !isDigits(whole) || (hasDot && fraction != "" && !isDigits(fraction)) {
		return 0, fmt.Errorf("%q is not %s", raw, what)
	}

	scale := int64(1)
	for i := 0; i < places; i++ {
		scale *= 10
	}
	units, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is too large for this tool", raw)
	}
	if units > (1<<62)/scale {
		return 0, fmt.Errorf("%q is too large for this tool", raw)
	}
	units *= scale

	for i := 0; i < places; i++ {
		digit := int64(0)
		if i < len(fraction) {
			digit = int64(fraction[i] - '0')
		}
		units += digit * (scale / 10)
		scale /= 10
	}
	if negative {
		units = -units
	}
	return units, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ---------- JSON ----------
//
// Amounts and weights go into the data file as their integer unit, not as a
// decimal string, so a reader of the file can never be in doubt about the unit
// and a re-read is exact. The field names in the structs that hold them say
// the unit out loud — grossWeightMg, ratePerGramPaise — for the same reason.

// UnmarshalJSON accepts either the integer paise this tool writes or a decimal
// string such as "1250.50", so a data file edited by hand in rupees still
// loads.
func (p *Paise) UnmarshalJSON(raw []byte) error {
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		*p = Paise(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read an amount from %s", string(raw))
	}
	parsed, err := ParseRupees(s)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

// UnmarshalJSON accepts either the integer milligrams this tool writes or a
// decimal string of grams.
func (m *Milligrams) UnmarshalJSON(raw []byte) error {
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		*m = Milligrams(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("could not read a weight from %s", string(raw))
	}
	parsed, err := ParseGrams(s)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// ---------- validation helpers ----------

var errNegativeWeight = errors.New("a weight cannot be negative")

func checkWeight(m Milligrams, what string) error {
	if m < 0 {
		return fmt.Errorf("%s: %w", what, errNegativeWeight)
	}
	if m > MaxWeight {
		return fmt.Errorf("%s is %s g, over this tool's %s g limit for one piece — check the decimal point",
			what, m.Grams(), MaxWeight.Grams())
	}
	return nil
}

func checkAmount(p Paise, what string) error {
	if p < 0 {
		return fmt.Errorf("%s cannot be negative", what)
	}
	if p > MaxAmount {
		return fmt.Errorf("%s is ₹%s, over this tool's limit — check the decimal point", what, p.Rupees())
	}
	return nil
}

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > MaxTextLen {
		s = s[:MaxTextLen]
	}
	return s
}
