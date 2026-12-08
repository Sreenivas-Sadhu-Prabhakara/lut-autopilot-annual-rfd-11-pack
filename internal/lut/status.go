package lut

import (
	"fmt"
	"sort"
)

// State is where an entity's LUT stands on a day.
type State string

const (
	// Covered: an LUT for this year is on record and the alert has not started.
	Covered State = "covered"
	// RenewDue: covered today, but inside the alert window with no LUT yet for
	// the coming year.
	RenewDue State = "renew-due"
	// Renewed: covered today and next year's LUT is already on record.
	Renewed State = "renewed"
	// Lapsed: there was an LUT last year and there is none in force today.
	Lapsed State = "lapsed"
	// Missing: no LUT in force today and none last year either.
	Missing State = "missing"
	// Ineligible: the entity has declared a prosecution that rules an LUT out.
	Ineligible State = "ineligible"
	// Dormant: the owner says this registration is not exporting.
	Dormant State = "dormant"
)

// UrgentDays: an unrenewed LUT is red for the last seven days of the year.
const UrgentDays = 7

// Status is one entity's answer for a day.
type Status struct {
	GSTIN       string `json:"gstin"`
	Name        string `json:"name"`
	State       State  `json:"state"`
	Level       string `json:"level"` // red, amber, green, grey
	FY          FY     `json:"fy"`
	ARN         string `json:"arn"`
	FiledOn     Date   `json:"filedOn"`
	ValidUntil  Date   `json:"validUntil"`
	DaysLeft    int    `json:"daysLeft"`
	NextFY      FY     `json:"nextFy"`
	NextARN     string `json:"nextArn"`
	AlertFrom   Date   `json:"alertFrom"`
	Headline    string `json:"headline"`
	Advice      string `json:"advice"`
	PendingFrom Date   `json:"pendingFrom"` // a filing for this year dated later than the day asked about
}

// AlertFrom is the first day of the renewal alert for the year that ends
// with fy.
func AlertFrom(fy FY, alertDays int) Date {
	if alertDays <= 0 {
		alertDays = DefaultAlertDays
	}
	return fy.End().AddDays(-alertDays)
}

// StatusOn works out where the entity stands on asOf.
func (e Entity) StatusOn(asOf Date, s Settings) Status {
	cur := FYOf(asOf)
	out := Status{
		GSTIN:      e.GSTIN,
		Name:       e.DisplayName(),
		FY:         cur,
		NextFY:     cur + 1,
		ValidUntil: cur.End(),
		DaysLeft:   asOf.DaysUntil(cur.End()),
		AlertFrom:  AlertFrom(cur, s.AlertDays),
	}
	if next, ok := e.FilingFor(cur + 1); ok {
		out.NextARN = next.ARN
	}

	switch {
	case e.Dormant:
		out.State, out.Level = Dormant, "grey"
		out.Headline = "Not exporting"
		out.Advice = "Marked as not exporting. File an LUT before the first zero-rated export if that changes."
		return out
	case e.Prosecuted:
		out.State, out.Level = Ineligible, "red"
		out.Headline = "LUT not available"
		out.Advice = "The eligibility declaration says this person has been prosecuted where the tax evaded exceeds ₹250 lakh. An LUT is not available: export under a bond, or on payment of IGST and claim the refund."
		return out
	}

	if f, ok := e.CoverOn(asOf); ok {
		out.ARN, out.FiledOn = f.ARN, f.FiledOn
		switch {
		case out.NextARN != "":
			out.State, out.Level = Renewed, "green"
			out.Headline = fmt.Sprintf("Covered; %s already filed", cur+1)
			out.Advice = fmt.Sprintf("The LUT for %s is on record (ARN %s). Nothing to do until next March.", cur+1, out.NextARN)
		case !asOf.Before(out.AlertFrom):
			out.State, out.Level = RenewDue, "amber"
			if out.DaysLeft < UrgentDays { // the last seven days, 25 to 31 March
				out.Level = "red"
			}
			out.Headline = fmt.Sprintf("Renew for %s: %s", cur+1, daysPhrase(out.DaysLeft))
			out.Advice = fmt.Sprintf("This LUT ends on %s. Prepare the RFD-11 pack for %s now and furnish it before the first export invoice dated on or after %s, or that invoice attracts IGST.", cur.End().Long(), cur+1, (cur + 1).Start().Long())
		default:
			out.State, out.Level = Covered, "green"
			out.Headline = fmt.Sprintf("Covered to %s", cur.End().Long())
			out.Advice = fmt.Sprintf("Renewal alert starts %s.", out.AlertFrom.Long())
		}
		return out
	}

	if f, ok := e.FilingFor(cur); ok {
		out.PendingFrom = f.FiledOn
	}
	_, hadLastYear := e.FilingFor(cur - 1)
	out.Level = "red"
	if hadLastYear {
		out.State = Lapsed
		out.Headline = fmt.Sprintf("No LUT for %s: last year's has lapsed", cur)
	} else {
		out.State = Missing
		out.Headline = fmt.Sprintf("No LUT for %s", cur)
	}
	out.Advice = fmt.Sprintf("An export invoice dated today would have to charge IGST or go under a bond. Furnish the LUT for %s before the next export, and check invoices already raised this year under Invoice cover check.", cur)
	if !out.PendingFrom.IsZero() {
		out.Advice = fmt.Sprintf("The LUT for %s is recorded as filed on %s, after this date, so it does not cover exports on this day.", cur, out.PendingFrom.Long())
	}
	return out
}

func daysPhrase(n int) string {
	switch {
	case n == 0:
		return "ends today"
	case n == 1:
		return "1 day left"
	default:
		return fmt.Sprintf("%d days left", n)
	}
}

var levelRank = map[string]int{"red": 0, "amber": 1, "green": 2, "grey": 3}

// Board is every entity's status, worst first.
func (r *Register) Board(asOf Date) []Status {
	out := make([]Status, 0, len(r.Entities))
	for _, e := range r.Entities {
		out = append(out, e.StatusOn(asOf, r.Settings))
	}
	sort.SliceStable(out, func(a, b int) bool {
		if levelRank[out[a].Level] != levelRank[out[b].Level] {
			return levelRank[out[a].Level] < levelRank[out[b].Level]
		}
		return out[a].DaysLeft < out[b].DaysLeft
	})
	return out
}

// Counts is the strip above the board.
type Counts struct {
	Red   int `json:"red"`
	Amber int `json:"amber"`
	Green int `json:"green"`
	Grey  int `json:"grey"`
}

// Summarise counts the board by level.
func Summarise(rows []Status) Counts {
	var c Counts
	for _, s := range rows {
		switch s.Level {
		case "red":
			c.Red++
		case "amber":
			c.Amber++
		case "green":
			c.Green++
		default:
			c.Grey++
		}
	}
	return c
}
