package lut

import (
	"strings"
	"testing"
)

const sample = "27AAPFU0939F1ZV"

func sampleEntity() Entity {
	return Entity{
		GSTIN:     sample,
		LegalName: "Udyog Exports LLP",
		TradeName: "Udyog Handicrafts",
		Address:   "Plot 4, MIDC, Pune 411019",
		Place:     "Pune",
		Signatory: Person{Name: "Asha Kulkarni", Designation: "Designated Partner"},
		Witnesses: [2]Witness{
			{Name: "Ravi Deshpande", Address: "12 FC Road, Pune", Occupation: "Accountant"},
			{Name: "Meera Joshi", Address: "7 Baner Road, Pune", Occupation: "Business"},
		},
	}
}

func registerWith(t *testing.T, filings ...Filing) *Register {
	t.Helper()
	r := New()
	if _, err := r.PutEntity(sampleEntity()); err != nil {
		t.Fatal(err)
	}
	for _, f := range filings {
		if _, err := r.RecordFiling(sample, f); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func filing(t *testing.T, fy FY, arn, on string) Filing {
	return Filing{FY: fy, ARN: arn, FiledOn: d(t, on)}
}

func TestPutEntityValidatesAndKeepsFilings(t *testing.T) {
	r := New()
	bad := sampleEntity()
	bad.GSTIN = "27AAPFU0939F1ZX"
	if _, err := r.PutEntity(bad); err == nil {
		t.Fatal("bad GSTIN accepted")
	}
	noName := sampleEntity()
	noName.LegalName = "  "
	if _, err := r.PutEntity(noName); err == nil {
		t.Fatal("blank legal name accepted")
	}

	r = registerWith(t, filing(t, 2025, "AD270425000123A", "2025-04-02"))
	edit := sampleEntity()
	edit.GSTIN = " 27aapfu0939f1zv"
	edit.Address = "  New address  "
	edit.Filings = nil // an edit form never sends history
	saved, err := r.PutEntity(edit)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Address != "New address" || len(saved.Filings) != 1 || len(r.Entities) != 1 {
		t.Fatalf("edit lost data or duplicated: %+v", saved)
	}
	if !r.RemoveEntity(sample) || r.RemoveEntity(sample) || len(r.Entities) != 0 {
		t.Fatal("remove")
	}
}

func TestRecordFilingRules(t *testing.T) {
	r := registerWith(t)
	cases := []struct {
		name string
		f    Filing
	}{
		{"no year", Filing{ARN: "AD270425000123A", FiledOn: d(t, "2025-04-02")}},
		{"no ARN", filing(t, 2025, "", "2025-04-02")},
		{"ARN punctuation", filing(t, 2025, "AD27-0425-0001", "2025-04-02")},
		{"ARN too short", filing(t, 2025, "AD27", "2025-04-02")},
		{"no date", Filing{FY: 2025, ARN: "AD270425000123A"}},
		{"after year end", filing(t, 2025, "AD270425000123A", "2026-04-01")},
		{"far too early", filing(t, 2025, "AD270425000123A", "2024-10-01")},
	}
	for _, c := range cases {
		if _, err := r.RecordFiling(sample, c.f); err == nil {
			t.Errorf("%s: accepted", c.name)
		}
	}
	if _, err := r.RecordFiling("29AAGCB7383J1Z4", filing(t, 2025, "AD270425000123A", "2025-04-02")); err == nil {
		t.Error("filing for unknown entity accepted")
	}
	// March filing for the coming year is fine; re-recording a year replaces it.
	if _, err := r.RecordFiling(sample, filing(t, 2026, "ad27 0326 000999 b", "2026-03-20")); err != nil {
		t.Fatal(err)
	}
	e, _ := r.RecordFiling(sample, filing(t, 2026, "AD270326000999C", "2026-03-21"))
	if len(e.Filings) != 1 || e.Filings[0].ARN != "AD270326000999C" {
		t.Fatalf("replace: %+v", e.Filings)
	}
	r.RecordFiling(sample, filing(t, 2025, "AD270425000123A", "2025-04-02"))
	e2, _ := r.Find(sample)
	if e2.Filings[0].FY != 2026 || e2.Filings[1].FY != 2025 {
		t.Error("filings should be newest year first")
	}
	if !r.RemoveFiling(sample, 2026) || r.RemoveFiling(sample, 2026) {
		t.Error("RemoveFiling")
	}
}

func TestStatusAcrossTheYear(t *testing.T) {
	r := registerWith(t,
		filing(t, 2025, "AD270425000123A", "2025-04-02"),
	)
	s := Settings{AlertDays: 30}
	e := r.Entities[0]

	cases := []struct {
		on    string
		state State
		level string
		days  int
	}{
		{"2025-04-01", Missing, "red", 364},   // the day before the first LUT was filed
		{"2025-04-02", Covered, "green", 363}, // filed today
		{"2026-02-28", Covered, "green", 31},
		{"2026-03-01", RenewDue, "amber", 30}, // the alert opens on 1 March
		{"2026-03-24", RenewDue, "amber", 7},
		{"2026-03-25", RenewDue, "red", 6},
		{"2026-03-31", RenewDue, "red", 0},
		{"2026-04-01", Lapsed, "red", 364},
	}
	for _, c := range cases {
		got := e.StatusOn(d(t, c.on), s)
		if got.State != c.state || got.Level != c.level || got.DaysLeft != c.days {
			t.Errorf("%s: %s/%s/%d, want %s/%s/%d", c.on, got.State, got.Level, got.DaysLeft, c.state, c.level, c.days)
		}
	}
	if got := e.StatusOn(d(t, "2026-03-05"), s); !strings.Contains(got.Headline, "2026-27") || got.AlertFrom.String() != "2026-03-01" {
		t.Errorf("headline/alert: %+v", got)
	}
	if got := e.StatusOn(d(t, "2025-04-01"), s); got.PendingFrom.String() != "2025-04-02" || !strings.Contains(got.Advice, "after this date") {
		t.Errorf("pending: %+v", got)
	}

	// Renew in March and the amber turns green; the new year starts covered.
	r.RecordFiling(sample, filing(t, 2026, "AD270326000999C", "2026-03-20"))
	e = r.Entities[0]
	if got := e.StatusOn(d(t, "2026-03-25"), s); got.State != Renewed || got.Level != "green" {
		t.Errorf("renewed: %+v", got)
	}
	if got := e.StatusOn(d(t, "2026-04-01"), s); got.State != Covered || got.ARN != "AD270326000999C" {
		t.Errorf("new year: %+v", got)
	}

	// A longer alert window opens earlier.
	if got := e.StatusOn(d(t, "2027-02-15"), Settings{AlertDays: 60}); got.State != RenewDue {
		t.Errorf("60-day alert on 15 Feb: %s", got.State)
	}
}

func TestStatusDormantAndIneligible(t *testing.T) {
	e := sampleEntity()
	e.Dormant = true
	if got := e.StatusOn(d(t, "2026-06-01"), Settings{}); got.State != Dormant || got.Level != "grey" {
		t.Errorf("dormant: %+v", got)
	}
	e.Dormant, e.Prosecuted = false, true
	e.Filings = []Filing{filing(t, 2026, "AD270426000001A", "2026-04-01")}
	if got := e.StatusOn(d(t, "2026-06-01"), Settings{}); got.State != Ineligible || got.Level != "red" {
		t.Errorf("ineligible: %+v", got)
	}
}

func TestBoardOrderAndCounts(t *testing.T) {
	r := registerWith(t, filing(t, 2026, "AD270426000001A", "2026-04-01"))
	second := sampleEntity()
	second.GSTIN = "29AAPFU0939F1ZR"
	if err := ValidateGSTIN(second.GSTIN); err != nil {
		want, _ := GSTINCheckChar(second.GSTIN[:14])
		second.GSTIN = second.GSTIN[:14] + string(want)
	}
	second.LegalName = "Udyog Exports LLP (Karnataka)"
	if _, err := r.PutEntity(second); err != nil {
		t.Fatal(err)
	}
	third := sampleEntity()
	third.GSTIN = "07AAPFU0939F1Z" + string(mustCheck(t, "07AAPFU0939F1Z"))
	third.LegalName = "Dormant Branch"
	third.Dormant = true
	r.PutEntity(third)

	board := r.Board(d(t, "2026-06-01"))
	if len(board) != 3 || board[0].Level != "red" || board[1].Level != "green" || board[2].Level != "grey" {
		t.Fatalf("order: %+v", board)
	}
	if c := Summarise(board); c != (Counts{Red: 1, Green: 1, Grey: 1}) {
		t.Errorf("counts: %+v", c)
	}
}

func mustCheck(t *testing.T, first14 string) byte {
	t.Helper()
	c, err := GSTINCheckChar(first14)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
