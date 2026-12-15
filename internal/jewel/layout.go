package jewel

import (
	"fmt"
	"strings"
)

// THIS FILE IS THE ONLY PLACE THE INVOICE LAYOUT EXISTS.
//
// The field order below, the headings, the way the derivation is set out under
// each line — all of it is THIS TOOL'S OWN WORKING LAYOUT. It is not a
// prescribed form, it is not a published format, and nobody has approved it.
// We could not source a prescribed field layout for a jewellery tax invoice
// that we could reproduce with confidence, so rather than invent one and let
// the page imply it was official, the layout is disclosed as ours everywhere it
// appears: here, on the face of every printed bill, in the interface, in the
// README and on the explainer page.
//
// Before you hand one of these to a customer or put it in front of an auditor,
// check it against the particulars your own rules require on a tax invoice and
// against what your accountant tells you. Changing the layout means changing
// this file and nothing else.

// LayoutVersion is stamped onto every document so that a bill printed under an
// older layout still says which layout it was printed under.
const LayoutVersion = "jewellery-invoice-layout-v1 (this tool's own working layout)"

// LayoutDisclosure is the sentence printed on the face of every bill and shown
// in the interface. One string, one place, so the UI, the print view and the
// README cannot drift apart.
const LayoutDisclosure = "LAYOUT NOTICE: this invoice layout is this tool's own working layout. " +
	"It is not a prescribed or published form and it has not been approved by anyone. " +
	"Check the particulars against the rules that apply to you before filing or issuing."

// Render writes a document as plain text, ready to print or paste. The frozen
// figures on the document are the only thing it reads: it never recomputes
// anything and never consults today's rate, so a bill printed next year prints
// identically to the day it was issued.
func Render(doc Document, shop Shop) string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	rule := func() { line("%s", strings.Repeat("-", 76)) }

	// ---- head ----
	title := "TAX INVOICE"
	if doc.Kind == KindCorrection {
		title = "CORRECTION — SUPERSEDES " + doc.Supersedes
	}
	if doc.Status == StatusDraft {
		title = "DRAFT — NOT A FINAL " + title
	}
	line("%s", title)
	rule()
	if shop.Name != "" {
		line("%s", shop.Name)
	} else {
		line("(the shop's own name has not been entered)")
	}
	if shop.Place != "" {
		line("%s", shop.Place)
	}
	if shop.Phone != "" {
		line("Phone: %s", shop.Phone)
	}
	if shop.GSTIN != "" {
		line("GSTIN (as recorded, not verified by this tool): %s", shop.GSTIN)
	}
	if shop.BISRegistration != "" {
		line("BIS registration (as recorded, not verified by this tool): %s", shop.BISRegistration)
	}
	rule()
	line("Number        : %s", doc.Number)
	line("Issued on     : %s   (the business date on the face of the bill)", doc.IssuedOn)
	line("Recorded at   : %s   (when this tool wrote the entry)", doc.RecordedAt)
	line("Status        : %s", strings.ToUpper(string(doc.Status)))
	if doc.Kind == KindCorrection {
		line("Supersedes    : %s", doc.Supersedes)
		line("Reason        : %s", doc.Reason)
	}
	line("Customer      : %s", orDash(doc.Customer.Name))
	if doc.Customer.Place != "" {
		line("                %s", doc.Customer.Place)
	}
	if doc.Customer.GSTIN != "" {
		line("Customer GSTIN: %s   (as recorded, not verified by this tool)", doc.Customer.GSTIN)
	}

	// ---- drafts say why, at the top, before anything else ----
	if doc.Status == StatusDraft {
		rule()
		line("THIS IS A DRAFT. It is not a final tax invoice, because:")
		for _, reason := range doc.DraftReasons {
			line("  - %s", reason)
		}
		line("Confirm each figure in the tool, then issue the bill again.")
	}

	// ---- lines ----
	for i, l := range doc.Lines {
		rule()
		line("%d. %s   [tag %s]", i+1, orDash(l.Description), l.Tag)
		line("   HUID: %s", huidText(l))
		line("   Purity: %s · %d/1000 fine", orDash(l.PurityLabel), l.FinenessPerMille)
		line("   Weight: gross %s g   less %s g%s   net %s g",
			l.GrossWeightMg.Grams(), l.StoneWeightMg.Grams(), stoneNote(l), l.NetWeightMg.Grams())
		if l.WastageBp > 0 {
			line("   Wastage: %s%% of net = %s g   charged weight %s g",
				percentText(l.WastageBp), l.WastageWeightMg.Grams(), l.ChargedWeightMg.Grams())
		}
		line("   %s rate used: Rs %s per gram of FINE metal, for %s%s",
			titleCase(string(l.Metal)), l.RatePerGramFinePaise.Rupees(), l.RateEffectiveOn, rateSource(l))
		line("   which is Rs %s per gram at %s", l.RateAtPurityPaise.Rupees(), l.PurityCode)
		line("   How this line was worked out:")
		for _, step := range l.Derivation() {
			line("     %s", step)
		}
		line("   %-34s Rs %14s", "Metal value", l.MetalValuePaise.Rupees())
		if l.StoneValuePaise > 0 {
			line("   %-34s Rs %14s", "Stones", l.StoneValuePaise.Rupees())
		}
		line("   %-34s Rs %14s", "Making ("+string(l.MakingBasis)+")", l.MakingPaise.Rupees())
		if l.HallmarkPaise > 0 {
			line("   %-34s Rs %14s", "Hallmarking charge", l.HallmarkPaise.Rupees())
		}
		line("   %-34s Rs %14s", "GST on goods @ "+l.GoodsTax.Percent()+"%"+unconfirmedMark(l.GoodsTax), l.GoodsGST.Rupees())
		line("   %-34s Rs %14s", "GST on making @ "+l.MakingTax.Percent()+"%"+unconfirmedMark(l.MakingTax), l.MakingGST.Rupees())
		if l.HallmarkPaise > 0 {
			line("   %-34s Rs %14s", "GST on hallmarking @ "+l.HallmarkTax.Percent()+"%"+unconfirmedMark(l.HallmarkTax), l.HallmarkGST.Rupees())
		}
		line("   %-34s Rs %14s", "LINE TOTAL", l.LineTotal.Rupees())
	}

	// ---- foot ----
	rule()
	t := doc.Totals
	line("%-37s Rs %14s", "Goods (metal and stones)", t.GoodsValuePaise.Rupees())
	line("%-37s Rs %14s", "Making charges", t.MakingPaise.Rupees())
	if t.HallmarkPaise > 0 {
		line("%-37s Rs %14s", "Hallmarking charges", t.HallmarkPaise.Rupees())
	}
	line("%-37s Rs %14s", "GST", t.TotalGSTPaise.Rupees())
	line("%-37s Rs %14s", "TOTAL", t.TotalPaise.Rupees())
	line("%-37s %s g net, %s g charged", "Weight on this bill", t.NetWeightMg.Grams(), t.ChargedWeightMg.Grams())
	line("Amounts are in rupees. Rounding: %s, applied once to each amount, so the", string(HalfUp))
	line("lines add up to the total exactly.")
	if doc.Note != "" {
		rule()
		line("Note: %s", doc.Note)
	}
	rule()
	line("%s", HUIDNote)
	line("")
	line("%s", LayoutDisclosure)
	line("Layout: %s", doc.LayoutVersion)
	return b.String()
}

// huidText is the one place a HUID is turned into words for a reader. A piece
// with nothing recorded says exactly that and nothing more.
func huidText(l Line) string {
	switch l.HUIDState {
	case HUIDRecorded:
		return fmt.Sprintf("%s  (recorded as printed on the piece; not verified by this tool)", l.HUID)
	case HUIDMalformed:
		return fmt.Sprintf("%q is NOT six alphanumeric characters — CHECK THIS before issuing", l.HUID)
	default:
		return "not recorded in this register. " +
			"That is not a finding that the piece is unhallmarked, and not a finding about compliance either way."
	}
}

func unconfirmedMark(t TaxRate) string {
	if t.Confirmed {
		return ""
	}
	return " [RATE NOT CONFIRMED]"
}

func stoneNote(l Line) string {
	if strings.TrimSpace(l.StoneNote) == "" {
		return ""
	}
	return " (" + l.StoneNote + ")"
}

func rateSource(l Line) string {
	if strings.TrimSpace(l.RateSource) == "" {
		return ""
	}
	return " (source: " + l.RateSource + ")"
}

func percentText(bp int32) string {
	return fmt.Sprintf("%d.%02d", bp/100, abs32(bp%100))
}

// titleCase upper-cases the first letter, which is all the metal name needs.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
