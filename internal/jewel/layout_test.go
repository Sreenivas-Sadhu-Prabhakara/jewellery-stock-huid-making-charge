package jewel

import (
	"strings"
	"testing"
)

// Every bill must disclose, on its own face, that the layout is this tool's
// own. Nothing printed by this tool may imply it is a published form.
func TestEveryBillDisclosesThatTheLayoutIsThisToolsOwn(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	printed := Render(doc, r.Shop)

	if !strings.Contains(printed, LayoutDisclosure) {
		t.Error("the layout notice must be on the face of the bill")
	}
	if !strings.Contains(printed, LayoutVersion) {
		t.Error("the bill must name the layout version it was printed under")
	}
	if !strings.Contains(doc.LayoutVersion, "this tool's own") {
		t.Errorf("the stamped layout version must say whose it is: %q", doc.LayoutVersion)
	}
	for _, mustNot := range []string{"prescribed form", "as per rule", "statutory format"} {
		if strings.Contains(strings.ToLower(printed), mustNot) {
			t.Errorf("the bill must not imply the layout is official: found %q", mustNot)
		}
	}
}

func TestThePrintedBillShowsEveryDerivationTheCustomerNeeds(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101", HallmarkingPaise: 4500})
	printed := Render(doc, r.Shop)

	for _, want := range []string{
		"12.500",            // gross weight
		"2.300",             // the deduction
		"10.200",            // net weight
		"kundan stones",     // what the deduction was
		"916/1000 fine",     // the purity it was billed at
		"7500.00 per gram",  // the rate the owner entered
		"6870.00",           // the per-gram price that produced
		"70074.00",          // the metal value
		"AB1234",            // the HUID as recorded
		"Making (per-gram)", // the making basis, named
		"GST on goods",      // each tax, separately
		"GST on making",
		"GST on hallmarking",
		"Hallmarking charge",
		"TOTAL",
		"half-up to the nearest paisa", // the rounding mode, stated
		"Issued on",                    // the asserted business date
		"Recorded at",                  // the recording time, separately
	} {
		if !strings.Contains(printed, want) {
			t.Errorf("the printed bill is missing %q:\n%s", want, printed)
		}
	}
}

func TestAPieceWithNoHUIDPrintsNotRecordedAndNothingWorse(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "C-202"}) // the piece with no HUID
	printed := Render(doc, r.Shop)

	if !strings.Contains(printed, "not recorded in this register") {
		t.Errorf("an absent HUID must print as not recorded:\n%s", printed)
	}
	if !strings.Contains(printed, "not a finding that the piece is unhallmarked") {
		t.Error("the bill must disclaim the unhallmarked reading")
	}
	lower := strings.ToLower(printed)
	for _, forbidden := range []string{"hallmarking exempt", "exempt from hallmarking", "fully compliant", "hallmarking not required"} {
		if strings.Contains(lower, forbidden) {
			t.Errorf("the bill must not assert %q", forbidden)
		}
	}
}

func TestAMalformedHUIDPrintsAWarningOnTheBill(t *testing.T) {
	r := shopWithStock(t)
	if _, err := r.PutPiece(Piece{Tag: "M-1", Description: "Pendant", PurityCode: "22K", GrossWeightMg: 2000, HUID: "AB12"}); err != nil {
		t.Fatal(err)
	}
	doc := issueOne(t, r, LineRequest{Tag: "M-1"})
	printed := Render(doc, r.Shop)
	if !strings.Contains(printed, "NOT six alphanumeric characters") {
		t.Errorf("a mistyped HUID must be shouted about on the bill:\n%s", printed)
	}
	if !strings.Contains(printed, "CHECK THIS before issuing") {
		t.Error("the bill must tell the owner to check it")
	}
}

func TestARenderedBillIsStableAcrossCalls(t *testing.T) {
	// The print view reads only the frozen document, so two renders of the
	// same document are the same text. A render that consulted today's rate
	// or today's clock would drift.
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	if Render(doc, r.Shop) != Render(doc, r.Shop) {
		t.Error("rendering the same document twice gave different text")
	}
}

func TestTheShopNameMissingIsSaidPlainly(t *testing.T) {
	r := shopWithStock(t)
	r.Shop = Shop{}
	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	printed := Render(doc, r.Shop)
	if !strings.Contains(printed, "has not been entered") {
		t.Error("a bill with no seller details must say so rather than print a blank line")
	}
	if doc.Status != StatusDraft {
		t.Error("a bill with no seller details cannot be a final tax invoice")
	}
}

func TestAnUnverifiedGSTINIsLabelledAsRecordedOnly(t *testing.T) {
	r := shopWithStock(t)
	doc := issueOne(t, r, LineRequest{Tag: "B-101"})
	printed := Render(doc, r.Shop)
	if !strings.Contains(printed, "not verified by this tool") {
		t.Error("a recorded GSTIN must be labelled as recorded, not validated")
	}
}
