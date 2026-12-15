package jewel

import (
	"fmt"
	"sort"
)

// ---------- stock valuation ----------
//
// Stock can be valued on what it cost or on what the metal in it is worth
// today. Those are two different numbers answering two different questions, and
// the one thing this tool will not do is give you one figure that is partly one
// and partly the other.
//
// So the basis is CHOSEN, once, explicitly, and it is printed on the face of
// every valuation this tool produces. A piece that cannot be valued on the
// chosen basis — no cost recorded, no rate entered for its metal — is NAMED and
// left out of the total, never counted as nought. A total that quietly
// included a zero for the pieces it could not price would be the most expensive
// kind of wrong.

// ValuationBasis is the basis stock is valued on.
type ValuationBasis string

const (
	// BasisCost values every piece at what the shop paid for it, as recorded
	// on the piece. Today's metal rate is not used at all.
	BasisCost ValuationBasis = "cost"
	// BasisMetalRate values the metal in every piece at the rate in force on
	// the day asked about. What the shop paid is not used at all.
	BasisMetalRate ValuationBasis = "metal-rate"
)

// ParseValuationBasis reads a basis from a form, refusing anything else rather
// than falling back to one of them.
func ParseValuationBasis(raw string) (ValuationBasis, error) {
	switch ValuationBasis(trim(raw)) {
	case BasisCost:
		return BasisCost, nil
	case BasisMetalRate:
		return BasisMetalRate, nil
	}
	return "", fmt.Errorf("%q is not a valuation basis: use cost or metal-rate", raw)
}

// Describe is the sentence printed at the head of a valuation.
func (b ValuationBasis) Describe() string {
	switch b {
	case BasisCost:
		return "valued at COST — what the shop paid, as recorded against each piece. Today's metal rate is not used."
	case BasisMetalRate:
		return "valued at the METAL RATE in force on the day shown — rate per gram of fine metal × net weight × fineness. What the shop paid is not used."
	}
	return string(b)
}

// ValuedPiece is one line of a valuation.
type ValuedPiece struct {
	Tag         string     `json:"tag"`
	Description string     `json:"description"`
	PurityCode  string     `json:"purityCode"`
	Metal       Metal      `json:"metal"`
	NetWeightMg Milligrams `json:"netWeightMg"`
	// ValuePaise is the metal (or cost) value on the chosen basis.
	ValuePaise Paise `json:"valuePaise"`
	// StoneValuePaise is reported as its own figure and its own total. It is
	// never folded into a metal-rate valuation, because stones have no metal
	// rate.
	StoneValuePaise Paise `json:"stoneValuePaise"`
	// RateUsed is the rate the metal-rate basis used, empty on the cost basis.
	RateUsed        Paise     `json:"rateUsedPaise"`
	RateEffectiveOn Date      `json:"rateEffectiveOn"`
	HUIDState       HUIDState `json:"huidState"`
	HUID            string    `json:"huid"`
}

// Valuation is the whole stock valued on one stated basis on one stated day.
type Valuation struct {
	AsOf  Date           `json:"asOf"`
	Basis ValuationBasis `json:"basis"`
	// BasisNote is the sentence that goes on the face of it. It is part of
	// the result, not something the interface can forget to add.
	BasisNote    string        `json:"basisNote"`
	RoundingUsed string        `json:"roundingUsed"`
	Pieces       []ValuedPiece `json:"pieces"`
	// NotValued names every piece that could not be valued, and why. These
	// are NOT in the totals.
	NotValued []string `json:"notValued"`

	CountValued     int        `json:"countValued"`
	NetWeightMg     Milligrams `json:"netWeightMg"`
	TotalPaise      Paise      `json:"totalPaise"`
	StoneTotalPaise Paise      `json:"stoneTotalPaise"`
	// SoldExcluded is how many pieces were left out because a bill has
	// already been issued for them.
	SoldExcluded int `json:"soldExcluded"`
}

// Valuation values the unsold stock on the register's chosen basis.
//
// Pieces a bill has been issued for are out of stock and are excluded — and the
// count of them is reported, so a valuation that looks small has a visible
// reason.
func (r *Register) Valuation(asOf Date) Valuation {
	out := Valuation{
		AsOf:         asOf,
		Basis:        r.ValuationBasis,
		BasisNote:    r.ValuationBasis.Describe(),
		RoundingUsed: string(HalfUp),
		Pieces:       []ValuedPiece{},
		NotValued:    []string{},
	}

	for _, piece := range r.Pieces {
		if _, sold := r.SoldOn(piece.Tag); sold {
			out.SoldExcluded++
			continue
		}
		purity, ok := r.Purities.Find(piece.PurityCode)
		if !ok {
			out.NotValued = append(out.NotValued, fmt.Sprintf(
				"%s — purity grade %q is no longer in the shop's book, so there is no fineness to value it at",
				piece.Tag, piece.PurityCode))
			continue
		}

		row := ValuedPiece{
			Tag:             piece.Tag,
			Description:     piece.Description,
			PurityCode:      purity.Code,
			Metal:           purity.Metal,
			NetWeightMg:     piece.NetWeightMg(),
			StoneValuePaise: piece.StoneValuePaise,
			HUIDState:       piece.HUIDState(),
			HUID:            piece.HUID,
		}

		switch r.ValuationBasis {
		case BasisCost:
			if piece.CostPaise == 0 {
				out.NotValued = append(out.NotValued, fmt.Sprintf(
					"%s — no cost is recorded against it, and the basis is cost, so it is left out rather than counted as nought",
					piece.Tag))
				continue
			}
			row.ValuePaise = piece.CostPaise

		case BasisMetalRate:
			rate, ok := r.Rates.On(purity.Metal, asOf)
			if !ok {
				out.NotValued = append(out.NotValued, fmt.Sprintf(
					"%s — no %s rate has been entered for %s or any earlier day, so its metal is not valued (not valued at nought)",
					piece.Tag, purity.Metal, asOf))
				continue
			}
			// Net weight only: no wastage and no making charge. Stock is
			// metal in a tray, not a quotation.
			row.ValuePaise = Paise(divRound(
				int64(rate.PerGramFinePaise)*int64(row.NetWeightMg)*int64(purity.FinenessPerMille),
				MilligramsPerGram*FinenessPerMille))
			row.RateUsed = rate.PerGramFinePaise
			row.RateEffectiveOn = rate.EffectiveOn

		default:
			out.NotValued = append(out.NotValued, fmt.Sprintf(
				"%s — the valuation basis %q is not one this tool knows", piece.Tag, r.ValuationBasis))
			continue
		}

		out.Pieces = append(out.Pieces, row)
		out.CountValued++
		out.NetWeightMg += row.NetWeightMg
		out.TotalPaise += row.ValuePaise
		out.StoneTotalPaise += row.StoneValuePaise
	}
	return out
}

// HUIDBoard is the stock seen through what is recorded about its HUIDs.
//
// Read the words carefully, because the words are the point. "Not recorded"
// means this register has no HUID for the piece. It does NOT mean the piece is
// unhallmarked, it does NOT mean the piece is non-compliant, and the pieces
// with a HUID recorded are NOT thereby compliant. Whether a piece needs
// hallmarking at all is a question of regulation that this tool cannot answer
// and does not try to.
type HUIDBoard struct {
	Note        string        `json:"note"`
	Recorded    []ValuedPiece `json:"recorded"`
	NotRecorded []ValuedPiece `json:"notRecorded"`
	Malformed   []ValuedPiece `json:"malformed"`
	// Duplicates names any HUID recorded against more than one piece. A HUID
	// identifies one piece, so this is either a typing mistake or something
	// the owner needs to look at — either way it is surfaced loudly rather
	// than ignored.
	Duplicates []string `json:"duplicates"`
}

// HUIDs sorts the unsold stock into the three recorded states.
func (r *Register) HUIDs() HUIDBoard {
	out := HUIDBoard{
		Note:        HUIDNote,
		Recorded:    []ValuedPiece{},
		NotRecorded: []ValuedPiece{},
		Malformed:   []ValuedPiece{},
		Duplicates:  []string{},
	}
	seen := map[string][]string{}
	for _, piece := range r.Pieces {
		if _, sold := r.SoldOn(piece.Tag); sold {
			continue
		}
		purity, _ := r.Purities.Find(piece.PurityCode)
		row := ValuedPiece{
			Tag:         piece.Tag,
			Description: piece.Description,
			PurityCode:  piece.PurityCode,
			Metal:       purity.Metal,
			NetWeightMg: piece.NetWeightMg(),
			HUIDState:   piece.HUIDState(),
			HUID:        piece.HUID,
		}
		switch row.HUIDState {
		case HUIDRecorded:
			seen[piece.HUID] = append(seen[piece.HUID], piece.Tag)
			out.Recorded = append(out.Recorded, row)
		case HUIDNotRecorded:
			out.NotRecorded = append(out.NotRecorded, row)
		case HUIDMalformed:
			out.Malformed = append(out.Malformed, row)
		}
	}
	for huid, tags := range seen {
		if len(tags) > 1 {
			out.Duplicates = append(out.Duplicates, fmt.Sprintf("%s is recorded against %d pieces: %v", huid, len(tags), tags))
		}
	}
	// Map iteration order is not stable, and a list that reshuffles itself
	// every reload is a list nobody trusts.
	sort.Strings(out.Duplicates)
	return out
}
