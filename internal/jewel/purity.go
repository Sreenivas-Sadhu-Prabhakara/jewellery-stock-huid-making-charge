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
// THE FINENESS IS THE OWNER'S FIGURE. This tool ships a short seed list (see
// SeedPurities, the one place it lives): the gold grades are the BIS grades
// named in BIS's hallmarking FAQ, and each says where it came from. What your
// hallmarking centre actually marks on your stock and what you actually bill
// at are yours to confirm and to change here.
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

// Where the seeded gold grades come from. One place, with its date.
const (
	BISGradeSource  = "https://www.bis.gov.in/hallmarking-overview/hallmarking-faqs/hallmarking-faq/?lang=en"
	BISGradeChecked = "2026-12-22"
	bisBasis        = "BIS grade under IS 1417 (BIS hallmarking FAQ, Q4, " + BISGradeSource + ", checked " + BISGradeChecked + ") — confirm against the mark on your own stock before you bill at it"
	nineCaratBasis  = "9 carat is a voluntary BIS grade; 375 is 9 ÷ 24 of a thousand — confirm against the mark on your own stock before you bill at it"
	// legacySeedBasis is the note this tool put on every seeded gold grade
	// before 29 December 2026, when the seed was carat ÷ 24. It is kept only
	// so SeedUpdates can recognise an untouched old seed in a saved file.
	legacySeedBasis = "arithmetic conversion from carat (carat ÷ 24), rounded down as the trade quotes it — confirm against the mark on your own stock before you bill at it"
)

// SeedPurities is the starting list, so a new register is not useless. Every
// one of them is editable and deletable, and none of them is confirmed.
//
// Gold: 14K585, 18K750, 20K833, 22K916, 23K958, 24K995 as BIS lists them. Until
// 29 December 2026 this list held carat ÷ 24 instead (14K 583, 24K 1000, no
// 23K); SeedUpdates finds those in a saved file. A 24 carat 999 grade is not
// seeded because the BIS page read did not list it: add it if your stock is
// marked so.
func SeedPurities() []Purity {
	gold := func(code, label string, fineness int32, basis string) Purity {
		return Purity{Code: code, Label: label, Metal: Gold, FinenessPerMille: fineness, Basis: basis}
	}
	return []Purity{
		gold("24K", "24 carat gold", 995, bisBasis),
		gold("23K", "23 carat gold", 958, bisBasis),
		gold("22K", "22 carat gold", 916, bisBasis),
		gold("20K", "20 carat gold", 833, bisBasis),
		gold("18K", "18 carat gold", 750, bisBasis),
		gold("14K", "14 carat gold", 585, bisBasis),
		gold("9K", "9 carat gold", 375, nineCaratBasis),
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

// SeedUpdate is one grade in a saved book that still holds this tool's old
// carat ÷ 24 seed where the current seed says otherwise, or a current seed
// grade that the old seed never had.
type SeedUpdate struct {
	Code          string `json:"code"`
	SavedFineness int32  `json:"savedFineness"` // 0 when the grade is missing
	SeedFineness  int32  `json:"seedFineness"`
	Message       string `json:"message"`
}

// SeedUpdates names every grade that is still the untouched old seed and
// whose figure is now different, plus 23K if the book came from the old seed
// and lacks it. A grade the owner edited (its basis is no longer the old seed
// note) is theirs and is never named. Nothing is changed here.
func (b *PurityBook) SeedUpdates() []SeedUpdate {
	fromOldSeed := false
	for _, g := range b.Grades {
		if g.Basis == legacySeedBasis {
			fromOldSeed = true
		}
	}
	if !fromOldSeed {
		return nil
	}
	var out []SeedUpdate
	for _, seed := range SeedPurities() {
		g, ok := b.Find(seed.Code)
		switch {
		case !ok && seed.Code == "23K":
			out = append(out, SeedUpdate{Code: seed.Code, SeedFineness: seed.FinenessPerMille,
				Message: "23K958 is a BIS grade; this tool's seed left it out before 29 December 2026"})
		case ok && g.Basis == legacySeedBasis && g.FinenessPerMille != seed.FinenessPerMille:
			out = append(out, SeedUpdate{Code: seed.Code, SavedFineness: g.FinenessPerMille, SeedFineness: seed.FinenessPerMille,
				Message: fmt.Sprintf("%s is saved at %d/1000, this tool's carat ÷ 24 seed from its first release (15 December 2026) to 28 December 2026; the BIS grade is %s%d",
					seed.Code, g.FinenessPerMille, seed.Code, seed.FinenessPerMille)})
		}
	}
	return out
}

// ApplySeedUpdates takes the current seed for every grade still carrying the
// old seed note, keeping the owner's label, and adds a missing 23K. A grade
// whose figure changes comes back unconfirmed, so the owner re-checks it. It
// changes future bills and today's stock valuation only: issued bills carry
// their own fineness.
func (b *PurityBook) ApplySeedUpdates() []string {
	if len(b.SeedUpdates()) == 0 {
		return nil
	}
	var changed []string
	for _, seed := range SeedPurities() {
		g, ok := b.Find(seed.Code)
		if !ok && seed.Code == "23K" {
			b.Grades = append(b.Grades, seed)
			changed = append(changed, seed.Code)
			continue
		}
		if !ok || g.Basis != legacySeedBasis {
			continue
		}
		next := seed
		next.Label = g.Label
		next.Confirmed = g.Confirmed && g.FinenessPerMille == seed.FinenessPerMille
		if g.FinenessPerMille != seed.FinenessPerMille {
			changed = append(changed, seed.Code)
		}
		if _, err := b.Put(next); err != nil {
			continue // a seed always validates; nothing to lose here
		}
	}
	b.sort()
	return changed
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
