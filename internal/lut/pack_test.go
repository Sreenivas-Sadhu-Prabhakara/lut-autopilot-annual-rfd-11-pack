package lut

import (
	"strings"
	"testing"
)

func hasIssue(p Pack, field string, blocking bool) bool {
	for _, i := range p.Issues {
		if i.Field == field && i.Blocking == blocking {
			return true
		}
	}
	return false
}

func TestPackReadyWithPriorYear(t *testing.T) {
	r := registerWith(t, filing(t, 2025, "AD270425000123A", "2025-04-02"))
	p := r.Entities[0].BuildPack(2026, d(t, "2026-03-02"))
	if !p.Ready || len(p.Issues) != 0 {
		t.Fatalf("complete entity not ready: %+v", p.Issues)
	}
	if p.Prior == nil || p.Prior.ARN != "AD270425000123A" || p.Existing != nil {
		t.Fatalf("prior/existing: %+v %+v", p.Prior, p.Existing)
	}
	if p.PAN != "AAPFU0939F" || p.StateCode != "27" {
		t.Error("PAN/state")
	}
	for _, want := range []string{
		"Financial year 2026-27 (1 April 2026 to 31 March 2027)",
		"STATUS: ready to file",
		"AD270425000123A",
		"Udyog Exports LLP (GSTIN 27AAPFU0939F1ZV)",
		"(a) to export the goods within three months",
		"(c) to pay the tax due, with interest",
		"Ravi Deshpande", "12 FC Road, Pune", "Accountant",
		"Meera Joshi",
		"Asha Kulkarni", "Designated Partner",
		"Select the financial year 2026-27",
		"31 March 2027",
		"Nothing has been filed",
	} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("pack text lacks %q", want)
		}
	}
	if strings.Contains(p.Text, "[missing]") {
		t.Error("complete pack shows [missing]")
	}
}

func TestPackBlocksOnMissingWitnessesAndSignatory(t *testing.T) {
	e := sampleEntity()
	e.Witnesses[1] = Witness{Name: "Meera Joshi"} // no address or occupation
	e.Signatory.Name = ""
	e.Place = ""
	p := e.BuildPack(2026, d(t, "2026-03-02"))
	if p.Ready {
		t.Fatal("incomplete pack marked ready")
	}
	for _, f := range []string{"witness2", "signatory", "place"} {
		if !hasIssue(p, f, true) {
			t.Errorf("no blocking issue for %s: %+v", f, p.Issues)
		}
	}
	if !strings.Contains(p.Text, "NOT READY") || !strings.Contains(p.Text, "[missing]") {
		t.Error("text should flag the gaps")
	}
	if !strings.Contains(p.Text, "None on record for 2025-26") {
		t.Error("first LUT should say there is no prior year")
	}
}

func TestPackWitnessSanity(t *testing.T) {
	e := sampleEntity()
	e.Witnesses[1].Name = "ravi deshpande"
	p := e.BuildPack(2026, d(t, "2026-03-02"))
	if !hasIssue(p, "witness2", true) || p.Ready {
		t.Error("two identical witnesses must block")
	}
	e = sampleEntity()
	e.Witnesses[0].Name = "Asha Kulkarni"
	p = e.BuildPack(2026, d(t, "2026-03-02"))
	if !hasIssue(p, "witness1", false) || !p.Ready {
		t.Error("signatory as witness is a warning, not a block")
	}
}

func TestPackIneligibleExistingAndGapInHistory(t *testing.T) {
	r := registerWith(t,
		filing(t, 2024, "AD270424000001A", "2024-04-05"),
		filing(t, 2026, "AD270326000999C", "2026-03-20"),
	)
	e := r.Entities[0]
	p := e.BuildPack(2026, d(t, "2026-03-25"))
	if !hasIssue(p, "existing", false) {
		t.Error("existing filing should be noted")
	}
	if !hasIssue(p, "prior", false) {
		t.Error("missing 2025-26 record in a history should be noted")
	}
	e.Prosecuted = true
	p = e.BuildPack(2027, d(t, "2027-03-01"))
	if p.Ready || !hasIssue(p, "eligibility", true) {
		t.Error("prosecuted entity cannot have a ready LUT pack")
	}
}

// Since 10 July 2024 a service exporter has the FEMA period where it is longer
// than a year; the goods limit is still three months.
func TestUndertakingGivesTheLaterOfOneYearAndFEMA(t *testing.T) {
	text := registerWith(t).Entities[0].BuildPack(2027, d(t, "2027-03-01")).Text
	for _, want := range []string{
		"goods within three months",
		"one year from the date of the invoice, or within the period allowed under FEMA including any extension the RBI permits, whichever is later",
		"within fifteen days after",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("pack lacks %q", want)
		}
	}
}

func TestParseInvoices(t *testing.T) {
	text := "Invoice,Date,Value,Rate\n" +
		"EXP/001, 2026-03-28, \"1,00,000\", 18\n" +
		"\n" +
		"EXP/002,2026-04-01,50000.50\n" +
		"EXP/003,01-04-2026,100\n" +
		"EXP/004,2026-04-03,abc\n" +
		",2026-04-03,10\n" +
		"EXP/005,2026-04-03\n" +
		"EXP/006,2026-04-05,2000,5\n" +
		"EXP/007,2026-04-05,2000,120\n"
	invs, warnings, err := ParseInvoices(text, 1800)
	if err != nil {
		t.Fatal(err)
	}
	if len(invs) != 3 {
		t.Fatalf("parsed %d invoices: %+v", len(invs), invs)
	}
	if invs[0].Value != 10000000 || invs[1].RateBP != 1800 || invs[2].RateBP != 500 {
		t.Errorf("values/rates: %+v", invs)
	}
	if len(warnings) != 5 || !strings.HasPrefix(warnings[0], "line 5:") {
		t.Errorf("warnings: %q", warnings)
	}
	// A first line that is a mistyped invoice, not a header, is reported.
	_, warnings, _ = ParseInvoices("EXP/1,2026-13-01,500\n", 1800)
	if len(warnings) != 1 {
		t.Errorf("bad first line swallowed as a header: %q", warnings)
	}
	// Unquoted Indian grouping is refused, not misread as value 4 at 50%.
	invs, warnings, _ = ParseInvoices("EXP/1,2026-04-01,4,50,000\nEXP/2,2026-04-01,1,000\nEXP/3,2026-04-01,\"1,000\",5\n", 1800)
	if len(invs) != 1 || invs[0].Value != 100000 || len(warnings) != 2 || !strings.Contains(warnings[1], "line 2: too many columns") {
		t.Errorf("unquoted commas: %+v %q", invs, warnings)
	}
	// A spreadsheet paste is tab-separated, and its amounts keep their commas.
	invs, warnings, _ = ParseInvoices("Invoice\tDate\tValue\nEXP/9\t2026-04-01\t4,50,000.25\n", 1800)
	if len(invs) != 1 || invs[0].Value != 45000025 || len(warnings) != 0 {
		t.Errorf("tab paste: %+v %q", invs, warnings)
	}
	if _, _, err := ParseInvoices("a,\"b\n", 1800); err == nil {
		t.Error("broken CSV quoting should be an error")
	}
}

func TestCheckInvoicesExposure(t *testing.T) {
	r := registerWith(t,
		filing(t, 2025, "AD270425000123A", "2025-04-02"),
		filing(t, 2026, "AD270426000777B", "2026-04-10"),
	)
	invs, _, _ := ParseInvoices(
		"EXP/101,2026-03-28,100000\n"+ // covered by 2025-26
			"EXP/102,2026-04-01,100000\n"+ // new year, LUT not yet filed
			"EXP/103,2026-04-09,50000.50,5\n"+ // still before filing
			"EXP/104,2026-04-10,200000\n"+ // filed that day: covered
			"EXP/105,2025-04-01,10000\n", // day before the first LUT
		1800)
	x := r.Entities[0].CheckInvoices(invs)
	covered := []bool{true, false, false, true, false}
	for i, row := range x.Rows {
		if row.Covered != covered[i] {
			t.Errorf("%s covered=%v: %s", row.Number, row.Covered, row.Reason)
		}
	}
	if !strings.Contains(x.Rows[1].Reason, "before the 2026-27 LUT was filed on 2026-04-10") {
		t.Errorf("reason: %s", x.Rows[1].Reason)
	}
	if !strings.Contains(x.Rows[4].Reason, "No LUT for 2025-26") && !strings.Contains(x.Rows[4].Reason, "before the 2025-26 LUT") {
		t.Errorf("reason: %s", x.Rows[4].Reason)
	}
	// Exposed: 18% of 1,00,000 + 5% of 50,000.50 + 18% of 10,000
	// = 18,000 + 2,500.03 (2,500.025 rounded half up) + 1,800 = 22,300.03
	if x.UncoveredIGST != 2230003 || x.UncoveredCount != 3 || x.CoveredCount != 2 {
		t.Errorf("totals: %+v", x)
	}
	if x.UncoveredValue != 16000050 || x.CoveredValue != 30000000 {
		t.Errorf("values: %d %d", x.UncoveredValue, x.CoveredValue)
	}
	if x.Rows[0].Exposed != 0 || x.Rows[0].IGST != 1800000 {
		t.Errorf("covered row should show IGST but zero exposure: %+v", x.Rows[0])
	}
	if x.Text["uncoveredIgst"] != "₹22,300.03" {
		t.Errorf("formatted: %s", x.Text["uncoveredIgst"])
	}

	e := r.Entities[0]
	e.Prosecuted = true
	if y := e.CheckInvoices(invs); y.CoveredCount != 0 {
		t.Error("an ineligible entity has no LUT cover")
	}
}

func TestCalendar(t *testing.T) {
	r := registerWith(t)
	dormant := sampleEntity()
	dormant.GSTIN = "07AAPFU0939F1Z" + string(mustCheck(t, "07AAPFU0939F1Z"))
	dormant.Dormant = true
	r.PutEntity(dormant)

	ics := r.Calendar(2026, 2, d(t, "2026-12-08"))
	if strings.Count(ics, "BEGIN:VEVENT") != 4 {
		t.Fatalf("want 2 years × 2 events for the one exporting entity:\n%s", ics)
	}
	for _, want := range []string{
		"DTSTART;VALUE=DATE:20270301", "DTSTART;VALUE=DATE:20270331",
		"DTSTART;VALUE=DATE:20280301", "DTSTART;VALUE=DATE:20280331",
		"UID:27AAPFU0939F1ZV-2026-alert@", "DTSTAMP:20261208T000000Z",
		"Prepare LUT (RFD-11) for 2027-28",
	} {
		if !strings.Contains(ics, want) {
			t.Errorf("calendar lacks %q", want)
		}
	}
	for _, l := range strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("unfolded line of %d octets: %q", len(l), l)
		}
	}
	if strings.Contains(strings.ReplaceAll(ics, "\r\n", ""), "\n") {
		t.Error("bare LF in calendar")
	}
	if !strings.Contains(icsEscape("a,b;c\\d"), `a\,b\;c\\d`) {
		t.Error("escape")
	}
}

// TestDocsWorkedExample pins the figures quoted on the Pages explainer.
func TestDocsWorkedExample(t *testing.T) {
	r := registerWith(t, filing(t, 2026, "AD270426000456B", "2026-04-03"))
	s := Settings{AlertDays: 30}
	e2 := r.Entities[0]
	for on, want := range map[string]string{
		"2027-02-28": "Covered to 31 March 2027",
		"2027-03-10": "Renew for 2027-28: 21 days left",
		"2027-04-01": "No LUT for 2027-28: last year's has lapsed",
	} {
		if got := e2.StatusOn(d(t, on), s); got.Headline != want {
			t.Errorf("%s: %q, want %q", on, got.Headline, want)
		}
	}
	if got := e2.StatusOn(d(t, "2027-03-25"), s); got.Level != "red" || got.DaysLeft != 6 {
		t.Errorf("25 March: %+v", got)
	}

	invs, warnings, err := ParseInvoices(
		"EXP/2027-28/001, 2027-04-02, \"4,50,000\", 18\n"+
			"EXP/2027-28/002, 2027-04-08, \"1,20,000.50\", 5\n"+
			"EXP/2027-28/003, 2027-04-12, \"2,00,000\", 18\n", 1800)
	if err != nil || len(warnings) != 0 {
		t.Fatal(err, warnings)
	}
	e, _ := r.RecordFiling(sample, filing(t, 2027, "AD270427000789C", "2027-04-10"))
	x := e.CheckInvoices(invs)
	if x.Text["uncoveredIgst"] != "₹87,000.03" || x.UncoveredCount != 2 || !x.Rows[2].Covered {
		t.Errorf("worked example: %+v", x)
	}
}
