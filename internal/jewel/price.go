package jewel

import (
	"fmt"
	"sort"
)

// ---------- the day's metal rate ----------
//
// The owner types the day's rate in. This tool does not and will not fetch it:
// it makes no outbound network call of any kind, there is no bullion feed here
// and there is no "live rate" anywhere in this repository. You read the rate
// off your association's board, your supplier's message or the paper, and you
// type it in.
//
// The rate is entered PER GRAM OF FINE METAL — the 24-carat, 999 figure — and
// every purity is priced from it by its own fineness. One figure a day per
// metal, which is how a bullion rate is quoted. The interface shows the
// per-gram price this produces for every grade in the book the moment you type
// it, so a 22-carat rate entered in the fine-rate box is obvious on the screen
// before it is on anybody's bill.

// Rate is one rate entry: what the metal was worth per gram of fine metal on a
// stated day. Rates are appended, never edited — the history is how a bill
// issued last week can still be explained this week.
type Rate struct {
	Metal Metal `json:"metal"`
	// PerGramFinePaise is the rate per gram of fine (999/1000) metal.
	PerGramFinePaise Paise `json:"perGramFinePaise"`
	// EffectiveOn is the business date the owner says this rate is for.
	EffectiveOn Date `json:"effectiveOn"`
	// RecordedAt is when this tool wrote the row — a separate fact from the
	// date the rate is for, and kept separate.
	RecordedAt Stamp `json:"recordedAt"`
	// Source is where the owner got it: their association's board, their
	// supplier, the paper. Free text, printed with the rate.
	Source string `json:"source"`
}

// Validate refuses a rate that cannot be a metal price.
func (r Rate) Validate() error {
	if r.Metal == "" {
		return fmt.Errorf("a rate needs a metal")
	}
	if r.PerGramFinePaise <= 0 {
		return fmt.Errorf("the %s rate must be more than nought per gram", r.Metal)
	}
	if r.PerGramFinePaise > MaxRate {
		return fmt.Errorf("₹%s a gram is over this tool's limit — the rate is per GRAM of fine metal, not per ten grams or per kilogram",
			r.PerGramFinePaise.Rupees())
	}
	if r.EffectiveOn.Zero() {
		return fmt.Errorf("a rate needs the date it is for")
	}
	return nil
}

// AtPurity is what one gram of a given grade is worth at this rate:
// rate × fineness ÷ 1000, one division, half-up. This is the figure the
// interface shows back as a sanity check the moment a rate is typed.
func (r Rate) AtPurity(finenessPerMille int32) Paise {
	return Paise(divRound(int64(r.PerGramFinePaise)*int64(finenessPerMille), FinenessPerMille))
}

// RateBook is the appended history of rates for every metal.
type RateBook struct {
	Rates []Rate `json:"rates"`
}

// Put appends a rate, replacing one already recorded for the same metal and
// the same day — typing today's rate twice corrects today, it does not create
// a second today. It never touches another day.
func (b *RateBook) Put(in Rate) (Rate, error) {
	in.Metal = Metal(trim(string(in.Metal)))
	in.Source = trim(in.Source)
	if err := in.Validate(); err != nil {
		return Rate{}, err
	}
	if in.RecordedAt == "" {
		in.RecordedAt = NowStamp()
	}
	for i, existing := range b.Rates {
		if existing.Metal == in.Metal && existing.EffectiveOn.Equal(in.EffectiveOn) {
			b.Rates[i] = in
			return in, nil
		}
	}
	if len(b.Rates) >= 20000 {
		return Rate{}, fmt.Errorf("this tool holds at most 20000 rate entries")
	}
	b.Rates = append(b.Rates, in)
	b.sort()
	return in, nil
}

// On is the rate for a metal on a given day: the latest entry whose effective
// date is that day or earlier.
//
// A day with no rate at or before it returns false, and every caller must say
// so out loud rather than pricing at nought. A bill cannot be made without a
// rate, and a stock valuation without a rate reports the metal as not valued,
// never as worthless.
func (b *RateBook) On(metal Metal, day Date) (Rate, bool) {
	var best Rate
	found := false
	for _, r := range b.Rates {
		if r.Metal != metal || r.EffectiveOn.After(day) {
			continue
		}
		if !found || r.EffectiveOn.After(best.EffectiveOn) {
			best, found = r, true
		}
	}
	return best, found
}

// Metals lists every metal the book has a rate for, for the interface.
func (b *RateBook) Metals() []Metal {
	seen := map[Metal]bool{}
	var out []Metal
	for _, r := range b.Rates {
		if !seen[r.Metal] {
			seen[r.Metal] = true
			out = append(out, r.Metal)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func (b *RateBook) sort() {
	sort.SliceStable(b.Rates, func(i, j int) bool {
		if b.Rates[i].Metal != b.Rates[j].Metal {
			return b.Rates[i].Metal < b.Rates[j].Metal
		}
		return b.Rates[i].EffectiveOn.After(b.Rates[j].EffectiveOn)
	})
}

// ---------- what one billed line comes to ----------

// LineRequest is what the counter asks for: which piece, how much wastage and
// what making charge to apply on this bill. Everything else is read from the
// piece, the purity book and the rate book.
type LineRequest struct {
	// Tag is the piece being sold.
	Tag string `json:"tag"`
	// Making overrides the piece's own making charge for this bill. Nil uses
	// the piece's.
	Making *Making `json:"making,omitempty"`
	// WastageBp overrides the piece's wastage for this bill. Nil uses the
	// piece's.
	WastageBp *int32 `json:"wastageBp,omitempty"`
	// HallmarkingPaise is a hallmarking charge recovered from the customer
	// on this line, if the shop recovers one. This tool ships no figure for
	// it and asserts nothing about whether it may be charged.
	HallmarkingPaise Paise `json:"hallmarkingPaise"`
}

// Line is one line of a bill, with every figure it was worked out from frozen
// into it.
//
// THIS IS THE SNAPSHOT. The rate, the fineness, the making basis and the tax
// rates are copied onto the line at the moment the bill is issued. Changing the
// rate tomorrow, correcting a fineness, or confirming a tax rate cannot reach
// back into a line that has already been issued — nothing recomputes a line
// after it is written, and a test in this package proves it by changing the
// rate and asserting that every issued document is byte-identical.
//
// Every one of these fields is printed on the bill. A customer at the counter
// can check the whole line with the scale in front of them and the rate they
// were quoted: weight, deduction, net, wastage, fineness, rate, per-gram price,
// making basis, each tax.
type Line struct {
	Tag         string `json:"tag"`
	Description string `json:"description"`

	// HUID exactly as it was recorded on the piece, and its state. A line for
	// a piece with no HUID recorded prints "not recorded" — never
	// "unhallmarked", never a tick.
	HUID      string    `json:"huid"`
	HUIDState HUIDState `json:"huidState"`

	// The purity, frozen.
	PurityCode       string `json:"purityCode"`
	PurityLabel      string `json:"purityLabel"`
	FinenessPerMille int32  `json:"finenessPerMille"`

	// The weights, all of them, with the net and the charged weight derived.
	GrossWeightMg   Milligrams `json:"grossWeightMg"`
	StoneWeightMg   Milligrams `json:"stoneWeightMg"`
	StoneNote       string     `json:"stoneNote"`
	NetWeightMg     Milligrams `json:"netWeightMg"`
	WastageBp       int32      `json:"wastageBp"`
	WastageWeightMg Milligrams `json:"wastageWeightMg"`
	ChargedWeightMg Milligrams `json:"chargedWeightMg"`

	// The rate, frozen, with the date it was for and the per-gram price it
	// produced at this line's fineness.
	Metal                Metal  `json:"metal"`
	RatePerGramFinePaise Paise  `json:"ratePerGramFinePaise"`
	RateEffectiveOn      Date   `json:"rateEffectiveOn"`
	RateSource           string `json:"rateSource"`
	RateAtPurityPaise    Paise  `json:"rateAtPurityPaise"`

	// The amounts.
	MetalValuePaise Paise       `json:"metalValuePaise"`
	StoneValuePaise Paise       `json:"stoneValuePaise"`
	GoodsValuePaise Paise       `json:"goodsValuePaise"`
	MakingBasis     MakingBasis `json:"makingBasis"`
	MakingPerGram   Paise       `json:"makingPerGramPaise"`
	MakingFlat      Paise       `json:"makingFlatPaise"`
	MakingPaise     Paise       `json:"makingPaise"`
	HallmarkPaise   Paise       `json:"hallmarkingPaise"`

	// The tax rates, frozen with their confirmation state as at issue.
	GoodsTax     TaxRate `json:"goodsTax"`
	MakingTax    TaxRate `json:"makingTax"`
	HallmarkTax  TaxRate `json:"hallmarkingTax"`
	GoodsGST     Paise   `json:"goodsGstPaise"`
	MakingGST    Paise   `json:"makingGstPaise"`
	HallmarkGST  Paise   `json:"hallmarkingGstPaise"`
	TotalGST     Paise   `json:"totalGstPaise"`
	LineTotal    Paise   `json:"lineTotalPaise"`
	RoundingUsed string  `json:"roundingUsed"`
}

// priceLine is the whole of the arithmetic, in one place.
//
// Every derived amount is ONE integer division of an int64 product, rounded
// half away from zero. There is no floating point on this path and no second
// rounding: a line is rounded once per component, components are added as
// integers, and the lines add to the invoice total exactly.
func priceLine(piece Piece, purity Purity, rate Rate, making Making, wastageBp int32,
	hallmark Paise, taxes TaxRates) (Line, error) {

	net := piece.NetWeightMg()
	if net == 0 && piece.StoneValuePaise == 0 {
		return Line{}, fmt.Errorf("piece %s has no metal weight left after the stone deduction and no stone value, so there is nothing to bill",
			piece.Tag)
	}

	// Wastage is extra METAL WEIGHT, a percentage of the net weight, priced
	// at the metal rate like the rest of the metal. It is not a charge and is
	// never folded into the making charge.
	wastage := Milligrams(divRound(int64(net)*int64(wastageBp), BasisPoints))
	charged := net + wastage

	// value = rate per gram of fine metal × weight in mg × fineness per mille
	//         ÷ (1000 mg/g × 1000 per mille)
	// One division. The product is at most 1e8 × 1e6 × 1e3 = 1e17, inside
	// int64, and the caps in money.go keep it there.
	metalValue := Paise(divRound(
		int64(rate.PerGramFinePaise)*int64(charged)*int64(purity.FinenessPerMille),
		MilligramsPerGram*FinenessPerMille))

	var makingAmount Paise
	switch making.Basis {
	case MakingPerGram:
		// Per gram of the weight actually charged for, which is the net plus
		// the wastage — the same weight the metal is priced on. The bill says
		// so on the line.
		makingAmount = Paise(divRound(int64(making.PerGramPaise)*int64(charged), MilligramsPerGram))
	case MakingFlat:
		makingAmount = making.FlatPaise
	case MakingNone:
		makingAmount = 0
	default:
		return Line{}, fmt.Errorf("piece %s: %q is not a making-charge basis", piece.Tag, making.Basis)
	}

	goods := metalValue + piece.StoneValuePaise
	gstOn := func(base Paise, r TaxRate) Paise {
		return Paise(divRound(int64(base)*int64(r.BasisPoints), BasisPoints))
	}

	line := Line{
		Tag:                  piece.Tag,
		Description:          piece.Description,
		HUID:                 piece.HUID,
		HUIDState:            piece.HUIDState(),
		PurityCode:           purity.Code,
		PurityLabel:          purity.Label,
		FinenessPerMille:     purity.FinenessPerMille,
		GrossWeightMg:        piece.GrossWeightMg,
		StoneWeightMg:        piece.StoneWeightMg,
		StoneNote:            piece.StoneNote,
		NetWeightMg:          net,
		WastageBp:            wastageBp,
		WastageWeightMg:      wastage,
		ChargedWeightMg:      charged,
		Metal:                purity.Metal,
		RatePerGramFinePaise: rate.PerGramFinePaise,
		RateEffectiveOn:      rate.EffectiveOn,
		RateSource:           rate.Source,
		RateAtPurityPaise:    rate.AtPurity(purity.FinenessPerMille),
		MetalValuePaise:      metalValue,
		StoneValuePaise:      piece.StoneValuePaise,
		GoodsValuePaise:      goods,
		MakingBasis:          making.Basis,
		MakingPerGram:        making.PerGramPaise,
		MakingFlat:           making.FlatPaise,
		MakingPaise:          makingAmount,
		HallmarkPaise:        hallmark,
		GoodsTax:             taxes.Metal,
		MakingTax:            taxes.Making,
		HallmarkTax:          taxes.Hallmarking,
		RoundingUsed:         string(HalfUp),
	}
	line.GoodsGST = gstOn(goods, taxes.Metal)
	line.MakingGST = gstOn(makingAmount, taxes.Making)
	line.HallmarkGST = gstOn(hallmark, taxes.Hallmarking)
	line.TotalGST = line.GoodsGST + line.MakingGST + line.HallmarkGST
	line.LineTotal = goods + makingAmount + hallmark + line.TotalGST
	return line, nil
}

// Derivation is the line written out the way a customer checks it, one string
// per step. It is built from the line's own frozen figures, so an old bill
// explains itself with the figures it was made from and not today's.
func (l Line) Derivation() []string {
	steps := []string{
		fmt.Sprintf("gross %s g − %s g deducted = net %s g",
			l.GrossWeightMg.Grams(), l.StoneWeightMg.Grams(), l.NetWeightMg.Grams()),
	}
	if l.WastageBp > 0 {
		steps = append(steps, fmt.Sprintf("wastage %d.%02d%% of net = %s g, charged weight %s g",
			l.WastageBp/100, l.WastageBp%100, l.WastageWeightMg.Grams(), l.ChargedWeightMg.Grams()))
	}
	steps = append(steps, fmt.Sprintf("%s rate ₹%s per gram fine × %d/1000 fine = ₹%s per gram at %s",
		l.Metal, l.RatePerGramFinePaise.Rupees(), l.FinenessPerMille,
		l.RateAtPurityPaise.Rupees(), l.PurityCode))
	steps = append(steps, fmt.Sprintf("₹%s per gram fine × %s g × %d ÷ 1000000 = ₹%s metal value (%s)",
		l.RatePerGramFinePaise.Rupees(), l.ChargedWeightMg.Grams(), l.FinenessPerMille,
		l.MetalValuePaise.Rupees(), l.RoundingUsed))
	if l.StoneValuePaise > 0 {
		steps = append(steps, fmt.Sprintf("stones charged separately: ₹%s", l.StoneValuePaise.Rupees()))
	}
	switch l.MakingBasis {
	case MakingPerGram:
		steps = append(steps, fmt.Sprintf("making ₹%s per gram × %s g charged = ₹%s",
			l.MakingPerGram.Rupees(), l.ChargedWeightMg.Grams(), l.MakingPaise.Rupees()))
	case MakingFlat:
		steps = append(steps, fmt.Sprintf("making flat ₹%s for the piece", l.MakingPaise.Rupees()))
	case MakingNone:
		steps = append(steps, "no making charge on this line")
	}
	if l.HallmarkPaise > 0 {
		steps = append(steps, fmt.Sprintf("hallmarking charge ₹%s", l.HallmarkPaise.Rupees()))
	}
	for _, g := range []struct {
		base Paise
		rate TaxRate
		amt  Paise
		what string
	}{
		{l.GoodsValuePaise, l.GoodsTax, l.GoodsGST, "goods"},
		{l.MakingPaise, l.MakingTax, l.MakingGST, "making"},
		{l.HallmarkPaise, l.HallmarkTax, l.HallmarkGST, "hallmarking"},
	} {
		if g.base == 0 {
			continue
		}
		note := ""
		if !g.rate.Confirmed {
			note = " — RATE NOT CONFIRMED"
		}
		steps = append(steps, fmt.Sprintf("GST on %s: ₹%s × %s%% = ₹%s%s",
			g.what, g.base.Rupees(), g.rate.Percent(), g.amt.Rupees(), note))
	}
	steps = append(steps, fmt.Sprintf("line total ₹%s", l.LineTotal.Rupees()))
	return steps
}
