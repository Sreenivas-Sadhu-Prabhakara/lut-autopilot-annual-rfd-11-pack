package lut

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func d(t *testing.T, s string) Date {
	t.Helper()
	out, err := ParseDate(s)
	if err != nil || out.IsZero() {
		t.Fatalf("bad test date %q: %v", s, err)
	}
	return out
}

func TestFYOfBoundaries(t *testing.T) {
	cases := map[string]string{
		"2026-03-31": "2025-26",
		"2026-04-01": "2026-27",
		"2026-12-08": "2026-27",
		"2027-01-01": "2026-27",
		"2099-04-01": "2099-00",
	}
	for day, want := range cases {
		if got := FYOf(d(t, day)).String(); got != want {
			t.Errorf("FYOf(%s) = %s, want %s", day, got, want)
		}
	}
	fy := FY(2026)
	if fy.Start().String() != "2026-04-01" || fy.End().String() != "2027-03-31" {
		t.Errorf("FY 2026 runs %s to %s", fy.Start(), fy.End())
	}
}

func TestParseFY(t *testing.T) {
	for _, in := range []string{"2026-27", "2026-2027", "FY 2026-27", "fy2026-27", "2026"} {
		got, err := ParseFY(in)
		if err != nil || got != 2026 {
			t.Errorf("ParseFY(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "2026-28", "2016-17", "abc", "2026-2028"} {
		if _, err := ParseFY(in); err == nil {
			t.Errorf("ParseFY(%q) accepted", in)
		}
	}
}

func TestFYJSONRoundTrip(t *testing.T) {
	raw, _ := json.Marshal(struct {
		F FY   `json:"f"`
		D Date `json:"d"`
		Z Date `json:"z"`
	}{FY(2025), NewDate(2025, time.April, 3), Date{}})
	if string(raw) != `{"f":"2025-26","d":"2025-04-03","z":""}` {
		t.Fatalf("marshal: %s", raw)
	}
	var back struct {
		F FY   `json:"f"`
		D Date `json:"d"`
		Z Date `json:"z"`
	}
	if err := json.Unmarshal(raw, &back); err != nil || back.F != 2025 || back.D.String() != "2025-04-03" || !back.Z.IsZero() {
		t.Fatalf("unmarshal: %+v %v", back, err)
	}
	var n struct{ F FY }
	if err := json.Unmarshal([]byte(`{"F":2024}`), &n); err != nil || n.F != 2024 {
		t.Fatalf("numeric FY: %v %v", n.F, err)
	}
	if err := json.Unmarshal([]byte(`{"F":"nonsense"}`), &n); err == nil {
		t.Fatal("bad FY accepted")
	}
}

func TestDaysUntil(t *testing.T) {
	if n := d(t, "2027-03-01").DaysUntil(d(t, "2027-03-31")); n != 30 {
		t.Errorf("1 to 31 March = %d", n)
	}
	if n := d(t, "2027-04-02").DaysUntil(d(t, "2027-03-31")); n != -2 {
		t.Errorf("backwards = %d", n)
	}
	if _, err := ParseDate("31/03/2027"); err == nil {
		t.Error("non-ISO date accepted")
	}
}

func TestGSTINCheckChar(t *testing.T) {
	// 27AAPFU0939F1ZV is the sample GSTIN used throughout GST documentation.
	if err := ValidateGSTIN("27AAPFU0939F1ZV"); err != nil {
		t.Fatalf("published sample rejected: %v", err)
	}
	if err := ValidateGSTIN("27AAPFU0939F1ZW"); err == nil || !strings.Contains(err.Error(), "expected V") {
		t.Errorf("wrong check char: %v", err)
	}
	// Swapping two digits must be caught.
	if err := ValidateGSTIN("27AAPFU9039F1ZV"); err == nil {
		t.Error("transposition not caught")
	}
	for _, bad := range []string{"", "27AAPFU0939F1Z", "27aapfu0939f1zv", "2XAAPFU0939F1ZV", "27AAPFU0939F0ZV"} {
		if err := ValidateGSTIN(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := NormaliseGSTIN(" 27aapfu 0939f1zv "); got != "27AAPFU0939F1ZV" {
		t.Errorf("normalise = %q", got)
	}
	if StateCode("27AAPFU0939F1ZV") != "27" || PAN("27AAPFU0939F1ZV") != "AAPFU0939F" {
		t.Error("state code or PAN slice wrong")
	}
}

func TestMoney(t *testing.T) {
	cases := map[string]Money{
		"125000":       12500000,
		"1,25,000.50":  12500050,
		"₹ 4,500.5":    450050,
		"Rs. 10":       1000,
		".75":          75,
		"0":            0,
		"99,99,999.99": 999999999,
	}
	for in, want := range cases {
		got, err := ParseRupees(in)
		if err != nil || got != want {
			t.Errorf("ParseRupees(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "-5", "1.234", "12a", "1e5", "1.2.3"} {
		if _, err := ParseRupees(bad); err == nil {
			t.Errorf("ParseRupees(%q) accepted", bad)
		}
	}
	if s := Money(1234567890).String(); s != "₹1,23,45,678.90" {
		t.Errorf("format = %s", s)
	}
	if s := Money(99905).String(); s != "₹999.05" {
		t.Errorf("format small = %s", s)
	}
	if s := Money(100000).String(); s != "₹1,000.00" {
		t.Errorf("format thousand = %s", s)
	}
}

func TestRatesAndRounding(t *testing.T) {
	for in, want := range map[string]int64{"18": 1800, "0.1": 10, "12.5%": 1250, "5": 500, "0.25": 25} {
		got, err := ParseRatePercent(in)
		if err != nil || got != want {
			t.Errorf("ParseRatePercent(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"101", "18.555", "x", ""} {
		if _, err := ParseRatePercent(bad); err == nil {
			t.Errorf("rate %q accepted", bad)
		}
	}
	// 18% of ₹0.03 = 0.54 paise → 1 paisa; 18% of ₹0.02 = 0.36 → 0.
	if ApplyRate(3, 1800) != 1 || ApplyRate(2, 1800) != 0 {
		t.Error("half-up rounding wrong")
	}
	// 0.1% of ₹5 = 0.5 paise rounds up to 1 paisa: the exact half.
	if ApplyRate(500, 10) != 1 {
		t.Error("exact half should round up")
	}
	if ApplyRate(12500050, 1800) != 2250009 {
		t.Errorf("18%% of ₹1,25,000.50 = %d paise", ApplyRate(12500050, 1800))
	}
	if FormatRate(1800) != "18%" || FormatRate(25) != "0.25%" || FormatRate(1250) != "12.5%" {
		t.Error("FormatRate")
	}
}
