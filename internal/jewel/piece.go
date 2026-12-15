package jewel

import (
	"fmt"
	"strings"
)

// ---------- HUID ----------
//
// A HUID is assigned by BIS. This tool RECORDS it. It does not generate one,
// it cannot verify one, and it has no idea whether the code you typed belongs
// to the piece in your hand or to anything at all.
//
// The only check here is a shape check: a HUID is a six-character
// alphanumeric code, so six characters of letters and digits is a code-shaped
// thing and anything else is a typing mistake worth catching at the form.
// There is NO check digit here and there is not going to be one: inventing an
// algorithm and calling the result a validation would be the worst thing this
// tool could do.

// HUIDLength is the six characters a BIS HUID is written in.
const HUIDLength = 6

// HUIDState is what this tool knows about a piece's HUID, and is deliberately
// three states rather than two.
type HUIDState string

const (
	// HUIDRecorded means a code of the right shape is on the register.
	HUIDRecorded HUIDState = "recorded"
	// HUIDNotRecorded means nobody has entered one. This is NOT a finding
	// that the piece is unhallmarked, and NOT a finding that it is
	// non-compliant. It means this register has no HUID for it, and the only
	// thing that can settle the question is looking at the piece.
	HUIDNotRecorded HUIDState = "not recorded"
	// HUIDMalformed means something was entered that is not six alphanumeric
	// characters. It is surfaced loudly rather than treated as absent,
	// because a mistyped HUID that reads as "no HUID" is a lie in both
	// directions.
	HUIDMalformed HUIDState = "recorded but not in HUID shape"
)

// NormaliseHUID upper-cases and strips the spaces and hyphens people write a
// code with. It does not reject anything: what was typed is kept so that a
// malformed code can be shown back to whoever typed it.
func NormaliseHUID(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	if len(s) > 32 {
		s = s[:32]
	}
	return s
}

// HUIDShape reports which of the three states a recorded code is in. The name
// says "shape" because that is the whole of what is checked.
func HUIDShape(huid string) HUIDState {
	if huid == "" {
		return HUIDNotRecorded
	}
	if len(huid) != HUIDLength {
		return HUIDMalformed
	}
	for _, r := range huid {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'A' && r <= 'Z':
		default:
			return HUIDMalformed
		}
	}
	return HUIDRecorded
}

// HUIDNote is the sentence this tool shows wherever a HUID state is shown. It
// is one string in one place so that the interface, the invoice and the
// exports cannot drift into saying three different things.
const HUIDNote = "A HUID is assigned by BIS and recorded here as it is printed on the piece. " +
	"This tool checks only that it is six alphanumeric characters; it cannot verify a HUID against BIS or against anything else, " +
	"and it does not determine which pieces require hallmarking."

// ---------- making charges ----------

// MakingBasis is how a making charge is worked out. The two bases are never
// mixed and never added together on one line: a line is per-gram or it is
// flat, and the bill says which.
type MakingBasis string

const (
	// MakingPerGram charges a rate for every gram of weight charged for.
	MakingPerGram MakingBasis = "per-gram"
	// MakingFlat charges one amount for the piece however much it weighs.
	MakingFlat MakingBasis = "flat"
	// MakingNone charges nothing for making.
	MakingNone MakingBasis = "none"
)

// ParseMakingBasis reads a basis from a form, refusing anything it does not
// know rather than falling back to one of them. A form that posts an unknown
// basis is a bug or an attack, and either way the answer is to say no.
func ParseMakingBasis(raw string) (MakingBasis, error) {
	switch MakingBasis(strings.ToLower(strings.TrimSpace(raw))) {
	case MakingPerGram:
		return MakingPerGram, nil
	case MakingFlat:
		return MakingFlat, nil
	case MakingNone, "":
		return MakingNone, nil
	}
	return "", fmt.Errorf("%q is not a making-charge basis: use per-gram, flat or none", raw)
}

// Making is a making charge as it is set on a piece or typed on a line.
type Making struct {
	Basis MakingBasis `json:"basis"`
	// PerGramPaise is used when Basis is per-gram, and is per gram of the
	// weight the line charges for.
	PerGramPaise Paise `json:"perGramPaise"`
	// FlatPaise is used when Basis is flat.
	FlatPaise Paise `json:"flatPaise"`
}

// Validate refuses a making charge whose basis and figures disagree, which is
// how the two bases get conflated.
func (m Making) Validate() error {
	switch m.Basis {
	case MakingPerGram:
		if m.FlatPaise != 0 {
			return fmt.Errorf("a per-gram making charge cannot also carry a flat amount — pick one basis")
		}
		return checkAmount(m.PerGramPaise, "the per-gram making charge")
	case MakingFlat:
		if m.PerGramPaise != 0 {
			return fmt.Errorf("a flat making charge cannot also carry a per-gram rate — pick one basis")
		}
		return checkAmount(m.FlatPaise, "the flat making charge")
	case MakingNone, "":
		// An empty basis is "none": a piece typed in with no making charge at
		// all is valid, and Normalise fills the word in.
		if m.PerGramPaise != 0 || m.FlatPaise != 0 {
			return fmt.Errorf("the making basis is none, so clear the making charge figures")
		}
		return nil
	}
	return fmt.Errorf("%q is not a making-charge basis", m.Basis)
}

// Normalise tidies the figures to match the basis.
func (m Making) Normalise() Making {
	if m.Basis == "" {
		m.Basis = MakingNone
	}
	switch m.Basis {
	case MakingPerGram:
		m.FlatPaise = 0
	case MakingFlat:
		m.PerGramPaise = 0
	case MakingNone:
		m.PerGramPaise, m.FlatPaise = 0, 0
	}
	return m
}

// ---------- a piece of stock ----------

// Piece is one item in the shop's stock: what it is, what it weighs, what it is
// made of, what BIS code is written on it, and what the shop paid for it.
//
// Gross and net are kept as two separate recorded weights and the net is
// DERIVED, never typed, so the deduction is always visible and always adds up.
type Piece struct {
	// Tag is the shop's own tag number, and the key for this piece.
	Tag string `json:"tag"`
	// Description is what the customer is looking at.
	Description string `json:"description"`
	// PurityCode points at a grade in the purity book.
	PurityCode string `json:"purityCode"`
	// GrossWeightMg is the whole piece on the scale, stones included.
	GrossWeightMg Milligrams `json:"grossWeightMg"`
	// StoneWeightMg is what comes off the gross to leave metal: stones,
	// beads, thread, lac filling. It is one figure with a note rather than a
	// list, because the scale gives one figure.
	StoneWeightMg Milligrams `json:"stoneWeightMg"`
	// StoneNote says what the deduction is, printed on the bill beside it.
	StoneNote string `json:"stoneNote"`
	// StoneValuePaise is what the stones themselves are charged at, if they
	// are charged for. It is not metal and is not priced from a metal rate.
	StoneValuePaise Paise `json:"stoneValuePaise"`
	// HUID is the code printed on the piece, as recorded. Empty means not
	// recorded, which is its own state and is never read as unhallmarked.
	HUID string `json:"huid"`
	// Making is the shop's default making charge for this piece. A bill can
	// override it, and the bill records what it actually charged.
	Making Making `json:"making"`
	// WastageBp is the shop's default wastage for this piece in basis
	// points of net weight, if the shop charges wastage at all.
	WastageBp int32 `json:"wastageBp"`
	// CostPaise is what the shop paid for the piece, all in. It is the other
	// valuation basis and is optional: a shop that does not record cost
	// values its stock at the metal rate instead.
	CostPaise Paise `json:"costPaise"`
	// AcquiredOn is the business date the piece came in, as asserted by the
	// owner.
	AcquiredOn Date `json:"acquiredOn"`
	// RecordedAt is when this tool wrote the row. Separate from AcquiredOn,
	// always.
	RecordedAt Stamp `json:"recordedAt"`
	// Location is where in the shop it is: a case, a tray, the safe.
	Location string `json:"location"`
}

// NetWeightMg is the metal weight: gross less the deduction. It is derived on
// every read and never stored, so it cannot disagree with the two weights it
// comes from.
func (p Piece) NetWeightMg() Milligrams {
	net := p.GrossWeightMg - p.StoneWeightMg
	if net < 0 {
		return 0
	}
	return net
}

// HUIDState is the three-state answer for this piece.
func (p Piece) HUIDState() HUIDState { return HUIDShape(p.HUID) }

// Whether a piece is sold is NOT a field on the piece. It is derived by
// replaying the invoice register — see Register.SoldOn — so the stock list and
// the bills can never disagree about what went out of the door.

// Normalise tidies a piece coming from a form or a data file.
func (p Piece) Normalise() Piece {
	p.Tag = trim(p.Tag)
	p.Description = trim(p.Description)
	p.PurityCode = trim(p.PurityCode)
	p.StoneNote = trim(p.StoneNote)
	p.Location = trim(p.Location)
	p.HUID = NormaliseHUID(p.HUID)
	p.Making = p.Making.Normalise()
	return p
}

// Validate refuses a piece whose figures cannot produce an honest bill.
func (p Piece) Validate() error {
	if p.Tag == "" {
		return fmt.Errorf("a piece needs a tag number")
	}
	if p.PurityCode == "" {
		return fmt.Errorf("piece %s: choose the purity it is billed at", p.Tag)
	}
	if err := checkWeight(p.GrossWeightMg, fmt.Sprintf("piece %s gross weight", p.Tag)); err != nil {
		return err
	}
	if err := checkWeight(p.StoneWeightMg, fmt.Sprintf("piece %s stone weight", p.Tag)); err != nil {
		return err
	}
	if p.GrossWeightMg == 0 {
		return fmt.Errorf("piece %s: a gross weight of nought cannot be billed", p.Tag)
	}
	if p.StoneWeightMg > p.GrossWeightMg {
		return fmt.Errorf("piece %s: the stone weight %s g is more than the gross weight %s g",
			p.Tag, p.StoneWeightMg.Grams(), p.GrossWeightMg.Grams())
	}
	if err := checkAmount(p.StoneValuePaise, fmt.Sprintf("piece %s stone value", p.Tag)); err != nil {
		return err
	}
	if err := checkAmount(p.CostPaise, fmt.Sprintf("piece %s cost", p.Tag)); err != nil {
		return err
	}
	if err := p.Making.Validate(); err != nil {
		return fmt.Errorf("piece %s: %w", p.Tag, err)
	}
	if err := checkWastage(p.WastageBp); err != nil {
		return fmt.Errorf("piece %s: %w", p.Tag, err)
	}
	return nil
}

// MaxWastageBp caps wastage at fifty per cent, which is already absurd for a
// real piece and catches a figure typed as 300 meaning three per cent.
const MaxWastageBp = 5000

func checkWastage(bp int32) error {
	if bp < 0 {
		return fmt.Errorf("wastage cannot be negative")
	}
	if bp > MaxWastageBp {
		return fmt.Errorf("wastage of %d.%02d%% is over this tool's %d%% limit — check the figure",
			bp/100, bp%100, MaxWastageBp/100)
	}
	return nil
}
