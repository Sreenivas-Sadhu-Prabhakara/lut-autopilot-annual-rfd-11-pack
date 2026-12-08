// Package lut is the pure logic behind the LUT autopilot: Indian financial
// years, GSTIN validation, each entity's Letter of Undertaking history, the
// status of that LUT on any day, the March renewal alert, the RFD-11
// submission pack and the IGST exposure of export invoices that no LUT covers.
//
// Nothing here touches the network, the clock (except Today) or the disk.
package lut

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. The zero Date means "not
// recorded".
type Date struct{ t time.Time }

const isoDay = "2006-01-02"

// NewDate builds a Date from its parts.
func NewDate(year int, month time.Month, day int) Date {
	return Date{time.Date(year, month, day, 0, 0, 0, 0, time.UTC)}
}

// Today is the local calendar day.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// ParseDate reads YYYY-MM-DD. An empty string is the zero Date, not an error.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	parsed, err := time.Parse(isoDay, raw)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in the form YYYY-MM-DD", raw)
	}
	return Date{parsed}, nil
}

// IsZero reports whether the date was never recorded.
func (d Date) IsZero() bool { return d.t.IsZero() }

func (d Date) String() string {
	if d.IsZero() {
		return ""
	}
	return d.t.Format(isoDay)
}

// Long is the date as it is written on a form: 1 April 2026.
func (d Date) Long() string {
	if d.IsZero() {
		return ""
	}
	return d.t.Format("2 January 2006")
}

// Year, Month and Day expose the parts.
func (d Date) Year() int          { return d.t.Year() }
func (d Date) Month() time.Month  { return d.t.Month() }
func (d Date) Day() int           { return d.t.Day() }
func (d Date) Before(o Date) bool { return d.t.Before(o.t) }
func (d Date) After(o Date) bool  { return d.t.After(o.t) }
func (d Date) Equal(o Date) bool  { return d.t.Equal(o.t) }

// AddDays moves the date by whole days.
func (d Date) AddDays(n int) Date { return Date{d.t.AddDate(0, 0, n)} }

// DaysUntil counts whole days from d to later; negative if later is earlier.
func (d Date) DaysUntil(later Date) int {
	return int(later.t.Sub(d.t).Hours() / 24)
}

// MarshalJSON writes "YYYY-MM-DD", or "" for the zero date.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON reads "YYYY-MM-DD" or "".
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("a date must be a string: %w", err)
	}
	parsed, err := ParseDate(s)
	if err != nil {
		return err
	}
	*d = parsed
	return nil
}

// FY is an Indian financial year, named by the calendar year it starts in:
// FY(2026) runs from 1 April 2026 to 31 March 2027 and is written 2026-27.
type FY int

// FYOf is the financial year a day falls in.
func FYOf(d Date) FY {
	if d.Month() >= time.April {
		return FY(d.Year())
	}
	return FY(d.Year() - 1)
}

// Start is 1 April.
func (f FY) Start() Date { return NewDate(int(f), time.April, 1) }

// End is 31 March of the next calendar year, the last day an LUT for f covers.
func (f FY) End() Date { return NewDate(int(f)+1, time.March, 31) }

func (f FY) String() string { return fmt.Sprintf("%d-%02d", int(f), (int(f)+1)%100) }

// ParseFY accepts 2026-27, 2026-2027, FY 2026-27 or just 2026.
func ParseFY(raw string) (FY, error) {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.TrimSpace(strings.TrimPrefix(s, "FY"))
	first, second, hasSecond := strings.Cut(s, "-")
	year, err := strconv.Atoi(strings.TrimSpace(first))
	if err != nil || year < 2017 || year > 2200 {
		// GST, and with it the LUT, began on 1 July 2017.
		return 0, fmt.Errorf("%q is not a financial year from 2017-18 on, such as 2026-27", raw)
	}
	if hasSecond {
		next, err := strconv.Atoi(strings.TrimSpace(second))
		if err != nil || (next != year+1 && next != (year+1)%100) {
			return 0, fmt.Errorf("%q is not a financial year: the second year must follow the first", raw)
		}
	}
	return FY(year), nil
}

// MarshalJSON writes "2026-27".
func (f FY) MarshalJSON() ([]byte, error) { return json.Marshal(f.String()) }

// UnmarshalJSON reads "2026-27" or the number 2026.
func (f *FY) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		var n int
		if err2 := json.Unmarshal(raw, &n); err2 != nil {
			return fmt.Errorf("a financial year must be written like 2026-27")
		}
		s = strconv.Itoa(n)
	}
	parsed, err := ParseFY(s)
	if err != nil {
		return err
	}
	*f = parsed
	return nil
}
