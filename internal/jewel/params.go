package jewel

import "fmt"

// THIS IS THE ONLY FILE IN THIS TOOL THAT HOLDS A TAX RATE.
//
// Nothing else anywhere in this repository states, defaults to, or hard-codes a
// GST rate, a threshold, a fee or a penalty. If you are checking what this tool
// believes about tax, this file is the whole of it — and what it believes is
// deliberately nothing.
//
// GST on jewellery is not one rate. There is a rate on the metal, there is a
// question about the making charge — whether it is part of a composite supply
// with the goods or a separate supply of job work — and there is a question
// about what the hallmarking charge recovered from the customer is. Those are
// live questions that have moved with notifications and with circulars, and
// the answer also depends on things only the shop knows: whether the maker is
// registered, whether the work is job work, where the customer is.
//
// A guessed rate on a tax invoice is worse than no rate at all, because the
// invoice looks finished. So this tool ships every rate at nought and
// UNCONFIRMED, and an invoice with an unconfirmed rate on it cannot be issued
// as final — it stamps DRAFT and says which rate is still unconfirmed. The
// owner (or their accountant) enters each rate from the notification that
// applies to them and ticks it off. That tick is the only thing that makes a
// final invoice possible.

// TaxRate is one user-editable rate, in basis points, with the note and the
// confirmation that go with it.
type TaxRate struct {
	// Label is what the rate is for.
	Label string `json:"label"`
	// BasisPoints is the rate: 300 is 3 per cent, 0 is nought per cent.
	// Stored in basis points so a rate with a decimal stays exact.
	BasisPoints int32 `json:"basisPoints"`
	// Source is where the owner got it — the notification number, the
	// circular, their accountant's name, the date they checked.
	Source string `json:"source"`
	// Confirmed is the owner saying: I have checked this against the rules
	// that apply to me and this is my rate. Until every rate an invoice uses
	// is confirmed, the invoice is a draft.
	Confirmed bool `json:"confirmed"`
}

// Percent renders the rate for display: 300 bp becomes "3.00".
func (t TaxRate) Percent() string {
	return fmt.Sprintf("%d.%02d", t.BasisPoints/100, abs32(t.BasisPoints%100))
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// Validate keeps a rate inside the bounds of something that could be a tax
// rate at all. It does not and cannot say whether it is the RIGHT rate.
func (t TaxRate) Validate() error {
	if t.BasisPoints < 0 {
		return fmt.Errorf("%s: a tax rate cannot be negative", t.Label)
	}
	if t.BasisPoints > 10000 {
		return fmt.Errorf("%s: %s%% is over 100%% — rates here are per cent, so enter 3 for three per cent",
			t.Label, t.Percent())
	}
	return nil
}

// TaxRates is the set of rates one bill can need. Three separate rates, never
// one applied to everything, because the three things are different supplies
// and a shop whose accountant says they are all the same rate simply enters
// the same number three times and confirms each.
type TaxRates struct {
	// Metal is the rate on the value of the goods — the gold or silver,
	// and any stones charged for with it.
	Metal TaxRate `json:"metal"`
	// Making is the rate on making charges, whether per-gram or flat.
	Making TaxRate `json:"making"`
	// Hallmarking is the rate on a hallmarking charge recovered from the
	// customer.
	Hallmarking TaxRate `json:"hallmarking"`
}

// checkCurrentRules is the label this tool puts on every unverified figure, in
// the interface as well as the README.
const checkCurrentRules = "check current rules — this tool ships no rate"

// DefaultTaxRates is nought per cent on everything, unconfirmed. This is not a
// claim that the rate is nought. It is a refusal to guess, and the UI says so
// in those words.
func DefaultTaxRates() TaxRates {
	return TaxRates{
		Metal: TaxRate{
			Label:  "GST on the goods value (metal and any stones)",
			Source: checkCurrentRules,
		},
		Making: TaxRate{
			Label:  "GST on making charges",
			Source: checkCurrentRules,
		},
		Hallmarking: TaxRate{
			Label:  "GST on the hallmarking charge",
			Source: checkCurrentRules,
		},
	}
}

// Normalise restores the labels, which are this tool's and not the owner's to
// change, and leaves the figures alone.
func (t TaxRates) Normalise() TaxRates {
	d := DefaultTaxRates()
	t.Metal.Label, t.Making.Label, t.Hallmarking.Label = d.Metal.Label, d.Making.Label, d.Hallmarking.Label
	t.Metal.Source, t.Making.Source = trim(t.Metal.Source), trim(t.Making.Source)
	t.Hallmarking.Source = trim(t.Hallmarking.Source)
	return t
}

// Validate checks all three.
func (t TaxRates) Validate() error {
	for _, r := range []TaxRate{t.Metal, t.Making, t.Hallmarking} {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Unconfirmed names the rates the owner has not ticked off, in the words the
// invoice shows. Only the rates a bill actually uses are reported against that
// bill, so a shop that never charges separately for hallmarking is not blocked
// by a rate it does not use.
func (t TaxRates) Unconfirmed(usesMaking, usesHallmarking bool) []string {
	var out []string
	if !t.Metal.Confirmed {
		out = append(out, t.Metal.Label)
	}
	if usesMaking && !t.Making.Confirmed {
		out = append(out, t.Making.Label)
	}
	if usesHallmarking && !t.Hallmarking.Confirmed {
		out = append(out, t.Hallmarking.Label)
	}
	return out
}
