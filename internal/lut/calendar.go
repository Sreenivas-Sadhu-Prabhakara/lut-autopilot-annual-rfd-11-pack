package lut

import (
	"fmt"
	"strings"
)

// Calendar writes an iCalendar file with, for each exporting entity and each
// of the next years financial years ending from fromFY on, an all-day event on
// the alert day and one on 31 March. Imported into any calendar app it makes
// the March alert reach the owner without this tool running or anything being
// sent anywhere.
func (r *Register) Calendar(fromFY FY, years int, stamp Date) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\r\n") }
	line("BEGIN:VCALENDAR")
	line("VERSION:2.0")
	line("PRODID:-//Open MSME//LUT Autopilot//EN")
	line("CALSCALE:GREGORIAN")
	for _, e := range r.Entities {
		if e.Dormant || e.Prosecuted {
			continue
		}
		for fy := fromFY; fy < fromFY+FY(years); fy++ {
			alert := AlertFrom(fy, r.Settings.AlertDays)
			event(line, e, fy, "alert", alert, stamp,
				fmt.Sprintf("Prepare LUT (RFD-11) for %s: %s", fy+1, e.DisplayName()),
				fmt.Sprintf("The LUT for GSTIN %s ends on 31 March %d. Generate the RFD-11 pack in LUT Autopilot and furnish the LUT for %s before the first export invoice of the new year.", e.GSTIN, int(fy)+1, fy+1))
			event(line, e, fy, "expiry", fy.End(), stamp,
				fmt.Sprintf("Last day of %s LUT: %s", fy, e.DisplayName()),
				fmt.Sprintf("Export invoices dated from 1 April %d need the %s LUT (GSTIN %s), or they attract IGST.", int(fy)+1, fy+1, e.GSTIN))
		}
	}
	line("END:VCALENDAR")
	return b.String()
}

func event(line func(string), e Entity, fy FY, kind string, day, stamp Date, summary, description string) {
	compact := func(d Date) string { return strings.ReplaceAll(d.String(), "-", "") }
	line("BEGIN:VEVENT")
	line(fmt.Sprintf("UID:%s-%d-%s@lut-autopilot.openmsme", e.GSTIN, int(fy), kind))
	line("DTSTAMP:" + compact(stamp) + "T000000Z")
	line("DTSTART;VALUE=DATE:" + compact(day))
	line("DTEND;VALUE=DATE:" + compact(day.AddDays(1)))
	line(fold("SUMMARY:" + icsEscape(summary)))
	line(fold("DESCRIPTION:" + icsEscape(description)))
	line("BEGIN:VALARM")
	line("ACTION:DISPLAY")
	line(fold("DESCRIPTION:" + icsEscape(summary)))
	line("TRIGGER:PT9H")
	line("END:VALARM")
	line("END:VEVENT")
}

func icsEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`).Replace(s)
}

// fold splits a content line at 75 octets without cutting a UTF-8 character,
// as RFC 5545 requires.
func fold(s string) string {
	var b strings.Builder
	width := 0
	for _, r := range s {
		size := len(string(r))
		if width+size > 75 {
			b.WriteString("\r\n ")
			width = 1
		}
		b.WriteRune(r)
		width += size
	}
	return b.String()
}
