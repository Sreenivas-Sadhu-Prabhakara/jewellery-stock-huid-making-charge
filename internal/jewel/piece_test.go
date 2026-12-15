package jewel

import (
	"strings"
	"testing"
)

// A HUID is assigned by BIS. This tool records it and shape-checks it, and the
// three states it can be in are the whole of what it claims to know.
func TestHUIDShapeIsThreeStatesAndNothingMore(t *testing.T) {
	cases := []struct {
		in   string
		want HUIDState
	}{
		{"", HUIDNotRecorded},
		{"AB1234", HUIDRecorded},
		{"123456", HUIDRecorded},
		{"ABCDEF", HUIDRecorded},
		{"AB123", HUIDMalformed},   // five
		{"AB12345", HUIDMalformed}, // seven
		{"AB-123", HUIDMalformed},  // a hyphen survived normalising to five characters
		{"AB_234", HUIDMalformed},  // punctuation
		{"ab1234", HUIDRecorded},   // normalised to upper case before the check
		{"  AB1234  ", HUIDRecorded},
		{"AB 12 34", HUIDRecorded}, // spaces as people write it
	}
	for _, c := range cases {
		if got := HUIDShape(NormaliseHUID(c.in)); got != c.want {
			t.Errorf("HUIDShape(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The dangerous reading: no HUID on the register must never be reported as
// unhallmarked, and never as compliant. It is "not recorded" and nothing else.
func TestAPieceWithNoHUIDReadsAsNotRecorded(t *testing.T) {
	piece := Piece{Tag: "X", PurityCode: "22K", GrossWeightMg: 5000}
	if piece.HUIDState() != HUIDNotRecorded {
		t.Fatalf("state = %q", piece.HUIDState())
	}
	words := strings.ToLower(string(HUIDNotRecorded))
	for _, forbidden := range []string{"unhallmark", "non-compliant", "compliant", "fail", "missing"} {
		if strings.Contains(words, forbidden) {
			t.Errorf("the words for an absent HUID must not say %q: %q", forbidden, words)
		}
	}
	// And the sentence shown beside it must disclaim both verification and
	// any view on which pieces need hallmarking.
	for _, must := range []string{"BIS", "cannot verify", "does not determine which pieces require hallmarking"} {
		if !strings.Contains(HUIDNote, must) {
			t.Errorf("HUIDNote must contain %q: %q", must, HUIDNote)
		}
	}
}

func TestAMalformedHUIDIsLoudRatherThanTreatedAsAbsent(t *testing.T) {
	piece := Piece{Tag: "X", PurityCode: "22K", GrossWeightMg: 5000, HUID: NormaliseHUID("AB12")}
	if piece.HUIDState() != HUIDMalformed {
		t.Fatalf("state = %q, want malformed", piece.HUIDState())
	}
	if piece.HUIDState() == HUIDNotRecorded {
		t.Error("a mistyped HUID must not read as no HUID")
	}
}

func TestNetWeightNeverGoesNegative(t *testing.T) {
	piece := Piece{Tag: "X", PurityCode: "22K", GrossWeightMg: 1000, StoneWeightMg: 4000}
	if got := piece.NetWeightMg(); got != 0 {
		t.Errorf("net = %d, want 0 rather than a negative weight", got)
	}
	// And the piece itself is refused, so the clamp is a belt and the
	// validation is the braces.
	if err := piece.Validate(); err == nil {
		t.Error("stones heavier than the whole piece should be refused")
	}
}

func TestPieceValidation(t *testing.T) {
	ok := Piece{Tag: "A", PurityCode: "22K", GrossWeightMg: 10000}
	if err := ok.Validate(); err != nil {
		t.Fatalf("a plain piece should validate: %v", err)
	}
	bad := map[string]Piece{
		"no tag":          {PurityCode: "22K", GrossWeightMg: 10000},
		"no purity":       {Tag: "A", GrossWeightMg: 10000},
		"no weight":       {Tag: "A", PurityCode: "22K"},
		"negative weight": {Tag: "A", PurityCode: "22K", GrossWeightMg: -1},
		"absurd weight":   {Tag: "A", PurityCode: "22K", GrossWeightMg: MaxWeight + 1},
		"stones heavier":  {Tag: "A", PurityCode: "22K", GrossWeightMg: 100, StoneWeightMg: 200},
		"negative cost":   {Tag: "A", PurityCode: "22K", GrossWeightMg: 10000, CostPaise: -1},
		"bad making":      {Tag: "A", PurityCode: "22K", GrossWeightMg: 10000, Making: Making{Basis: MakingFlat, PerGramPaise: 1}},
		"absurd wastage":  {Tag: "A", PurityCode: "22K", GrossWeightMg: 10000, WastageBp: MaxWastageBp + 1},
	}
	for name, p := range bad {
		if err := p.Validate(); err == nil {
			t.Errorf("%s should have been refused", name)
		}
	}
}

func TestPutPieceRefusesAPurityNotInTheBook(t *testing.T) {
	r := New()
	_, err := r.PutPiece(Piece{Tag: "A", PurityCode: "— choose a purity —", GrossWeightMg: 10000})
	if err == nil {
		t.Fatal("an unknown purity code must be refused rather than used")
	}
	// Trap: a placeholder <option> label arriving as the submitted value must
	// not become a purity grade.
	if !strings.Contains(err.Error(), "not a purity grade") {
		t.Errorf("the refusal should name the problem: %v", err)
	}
}

func TestRecordedAtAndAcquiredOnAreSeparateFields(t *testing.T) {
	r := New()
	piece, err := r.PutPiece(Piece{
		Tag: "A", PurityCode: "22K", GrossWeightMg: 10000,
		AcquiredOn: MustParseDate("2026-01-05"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if piece.RecordedAt == "" {
		t.Error("the recording time must be stamped")
	}
	if piece.AcquiredOn.String() != "2026-01-05" {
		t.Error("the asserted business date must be kept as given")
	}
	if string(piece.RecordedAt) == piece.AcquiredOn.String() {
		t.Error("the two dates must not be the same field")
	}
}
