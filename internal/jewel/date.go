package jewel

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. Every date here is a date
// printed on a bill or written in a stock book, and a clock or a time zone has
// no business near it: comparing two time.Time values parsed in different
// zones is the classic way to be a day out.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only format read or written — what <input type="date"> sends and
// what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds.
func NewDate(year int, month time.Month, day int) Date {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Today is the machine's current day.
func Today() Date {
	n := time.Now()
	return Date{Year: n.Year(), Month: n.Month(), Day: n.Day()}
}

// Zero reports a date that was never set, which is a meaningful state: a piece
// whose acquisition date nobody wrote down.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or "" for a date never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC).Format(ISO)
}

// Before, After and Equal compare calendar days.
func (d Date) Before(o Date) bool { return d.String() < o.String() }
func (d Date) After(o Date) bool  { return d.String() > o.String() }
func (d Date) Equal(o Date) bool  { return d == o }

// ParseDate reads YYYY-MM-DD and refuses a day that does not exist in its
// month, so 2026-02-30 is an error rather than quietly becoming March. An
// empty string is the zero date, because "not recorded" is a real answer.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day rather than refusing it, so the
	// only reliable check is to format it back.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
}

// MustParseDate is for tests and literals in this repository, where a bad date
// is a bug rather than bad input.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// MarshalJSON writes the ISO string, and "" for the zero date so a date input
// will accept it back.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the ISO string this tool writes, and the year/month/day
// object an older data file might hold.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	if shape.Year == 0 && shape.Month == 0 && shape.Day == 0 {
		*d = Date{}
		return nil
	}
	*d = NewDate(shape.Year, shape.Month, shape.Day)
	return nil
}

// Stamp is the recording time of an entry in a legally significant register:
// when this tool wrote the row, in RFC 3339, as against the business date the
// owner asserted. The two are always separate fields and always separately
// labelled, because they answer different questions and an auditor asks both.
type Stamp string

// NowStamp is the recording time of an entry made now.
func NowStamp() Stamp { return Stamp(time.Now().UTC().Format(time.RFC3339)) }
