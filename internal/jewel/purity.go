package jewel

import (
	"fmt"
	"sort"
	"strings"
)

// Metal is which metal a rate and a piece are in. The list is the owner's:
// these two are seeded because a jeweller bills in one or both of them, and a
// shop that also sells platinum adds it.
type Metal string

// The seeded metals.
const (
	Gold   Metal = "gold"
	Silver Metal = "silver"
)

// Purity is one purity grade the shop sells in: the owner's own label for it
// and the fineness they bill it at, in parts per thousand.
//
// THE FINENESS IS THE OWNER'S FIGURE. This tool ships a short seed list and
// every entry in it is the plain arithmetic conversion from carat — a carat is
// one twenty-fourth part, so 22 carat is 22/24 of a thousand, 916.67, which
// this tool rounds down to 916 as the trade does. That arithmetic is all the
// seed is. It is not a reading of any standard, and what your hallmarking
// centre actually marks and what you actually bill at are yours to confirm and
// to change here.
type Purity struct {
	// Code is the short key used in the data file and on the bill: "22K",
	// "18K", "925". It identifies the grade; renaming it makes a new grade.
	Code string `json:"code"`
	// Label is how it reads on the invoice.
	Label string `json:"label"`
	// Metal is which metal the grade belongs to.
	Metal Metal `json:"metal"`
	// FinenessPerMille is parts of metal per thousand parts of alloy: 916 for
	// 22 carat as the trade bills it. Every valuation multiplies by this and
	// divides by 1000.
	FinenessPerMille int32 `json:"finenessPerMille"`
	// Basis records where the number came from, shown beside it in the
	// interface so nobody mistakes a seeded figure for a verified one.
	Basis string `json:"basis"`
	// Confirmed is set by the owner once they have checked the fineness
	// against their own stock and their own hallmarking centre. An
	// unconfirmed grade still bills, but the bill stays a draft.
	Confirmed bool `json:"confirmed"`
}

// caratBasis is the note put against every seeded grade. It says exactly what
// the number is and is not.
const caratBasis = "arithmetic conversion from carat (carat ÷ 24), rounded down as the trade quotes it — confirm against the mark on your own stock before you bill at it"

// SeedPurities is the starting list, so a new register is not useless. Every
// one of them is editable and deletable, and none of them is confirmed.
//
// There is deliberately no entry here that asserts anything about which grades
// may be hallmarked, which are permitted for sale, or what a mark means. That
// is BIS's to say and this tool does not say it.
func SeedPurities() []Purity {
	carat := func(k int32, label string) Purity {
		return Purity{
			Code:             fmt.Sprintf("%dK", k),
			Label:            label,
			Metal:            Gold,
			FinenessPerMille: (k * 1000) / 24, // integer division: 22K → 916
			Basis:            caratBasis,
		}
	}
	return []Purity{
		carat(24, "24 carat gold"),
		carat(22, "22 carat gold"),
		carat(20, "20 carat gold"),
		carat(18, "18 carat gold"),
		carat(14, "14 carat gold"),
		carat(9, "9 carat gold"),
		{
			Code: "925", Label: "Sterling silver (925)", Metal: Silver,
			FinenessPerMille: 925,
			Basis:            "the shop's own stated fineness for sterling — confirm what you bill at",
		},
		{
			Code: "999", Label: "Fine silver (999)", Metal: Silver,
			FinenessPerMille: 999,
			Basis:            "the shop's own stated fineness for fine silver — confirm what you bill at",
		},
	}
}

// Validate checks a grade is usable for arithmetic before it is saved.
func (p Purity) Validate() error {
	if strings.TrimSpace(p.Code) == "" {
		return fmt.Errorf("a purity grade needs a short code such as 22K")
	}
	if p.Metal == "" {
		return fmt.Errorf("purity grade %s: say which metal it is", p.Code)
	}
	if p.FinenessPerMille <= 0 || p.FinenessPerMille > FinenessPerMille {
		return fmt.Errorf("purity grade %s: fineness is parts per thousand, so it must be between 1 and 1000 — %d is not",
			p.Code, p.FinenessPerMille)
	}
	return nil
}

// Normalise tidies a grade as it comes in from a form or a data file.
func (p Purity) Normalise() Purity {
	p.Code = trim(p.Code)
	p.Label = trim(p.Label)
	p.Basis = trim(p.Basis)
	p.Metal = Metal(strings.ToLower(trim(string(p.Metal))))
	if p.Label == "" {
		p.Label = p.Code
	}
	return p
}

// Describe is what goes on the bill: "22 carat gold · 916/1000 fine".
func (p Purity) Describe() string {
	return fmt.Sprintf("%s · %d/1000 fine", p.Label, p.FinenessPerMille)
}

// PurityBook is the shop's set of grades, keyed by code.
type PurityBook struct {
	Grades []Purity `json:"grades"`
}

// Find returns the grade with that code.
func (b *PurityBook) Find(code string) (Purity, bool) {
	code = trim(code)
	for _, g := range b.Grades {
		if strings.EqualFold(g.Code, code) {
			return g, true
		}
	}
	return Purity{}, false
}

// Put adds or replaces a grade by code, keeping the list sorted by metal then
// descending fineness so the interface can show it without re-sorting.
//
// Editing the fineness of a grade changes what FUTURE bills come to and
// nothing else: every issued invoice carries its own copy of the fineness it
// was billed at, so this cannot reach backwards.
func (b *PurityBook) Put(in Purity) (Purity, error) {
	in = in.Normalise()
	if err := in.Validate(); err != nil {
		return Purity{}, err
	}
	for i, g := range b.Grades {
		if strings.EqualFold(g.Code, in.Code) {
			b.Grades[i] = in
			b.sort()
			return in, nil
		}
	}
	if len(b.Grades) >= 200 {
		return Purity{}, fmt.Errorf("this tool holds at most 200 purity grades")
	}
	b.Grades = append(b.Grades, in)
	b.sort()
	return in, nil
}

// Remove deletes a grade. Pieces and invoices that referenced it are not
// touched: an invoice keeps its own copy of the fineness, and a piece whose
// grade has gone is reported as such rather than quietly valued at nothing.
func (b *PurityBook) Remove(code string) bool {
	for i, g := range b.Grades {
		if strings.EqualFold(g.Code, trim(code)) {
			b.Grades = append(b.Grades[:i], b.Grades[i+1:]...)
			return true
		}
	}
	return false
}

// Confirm marks a grade as checked by the owner.
func (b *PurityBook) Confirm(code string, confirmed bool) bool {
	for i, g := range b.Grades {
		if strings.EqualFold(g.Code, trim(code)) {
			b.Grades[i].Confirmed = confirmed
			return true
		}
	}
	return false
}

func (b *PurityBook) sort() {
	sort.SliceStable(b.Grades, func(i, j int) bool {
		if b.Grades[i].Metal != b.Grades[j].Metal {
			return b.Grades[i].Metal < b.Grades[j].Metal
		}
		return b.Grades[i].FinenessPerMille > b.Grades[j].FinenessPerMille
	})
}

// Normalise tidies every grade and drops any that cannot be used for
// arithmetic, so a hand-edited data file cannot produce a silently wrong bill.
// The dropped codes are returned so the interface can say so out loud.
func (b *PurityBook) Normalise() []string {
	kept := b.Grades[:0]
	var dropped []string
	seen := map[string]bool{}
	for _, g := range b.Grades {
		g = g.Normalise()
		key := strings.ToLower(g.Code)
		if err := g.Validate(); err != nil || seen[key] {
			dropped = append(dropped, g.Code)
			continue
		}
		seen[key] = true
		kept = append(kept, g)
	}
	b.Grades = kept
	b.sort()
	return dropped
}
