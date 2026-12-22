package main

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sreenivas-sadhu-prabhakara/lut-autopilot-annual-rfd-11-pack/internal/lut"
)

const gstin = "27AAPFU0939F1ZV"

const entityJSON = `{
  "gstin": "27aapfu0939f1zv",
  "legalName": "Udyog Exports LLP",
  "address": "Plot 4, MIDC, Pune",
  "place": "Pune",
  "signatory": {"name": "Asha Kulkarni", "designation": "Designated Partner"},
  "witnesses": [
    {"name": "Ravi Deshpande", "address": "12 FC Road, Pune", "occupation": "Accountant"},
    {"name": "Meera Joshi", "address": "7 Baner Road, Pune", "occupation": "Business"}
  ]
}`

func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ui := fstest.MapFS{"index.html": {Data: []byte("<title>LUT</title>")}}
	ts := httptest.NewServer(NewServer(store, ui))
	t.Cleanup(ts.Close)
	return ts, path
}

func call(t *testing.T, ts *httptest.Server, method, path, body string) (int, string) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, ts.URL+path, reader)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestEndToEndRenewalCycle(t *testing.T) {
	ts, path := newTestServer(t)

	if code, body := call(t, ts, "GET", "/", ""); code != 200 || !strings.Contains(body, "<title>") {
		t.Fatalf("ui: %d %s", code, body)
	}
	if code, _ := call(t, ts, "PUT", "/api/entity", entityJSON); code != 200 {
		t.Fatal("put entity")
	}
	if code, body := call(t, ts, "PUT", "/api/entity", `{"gstin":"27AAPFU0939F1ZX","legalName":"x"}`); code != 400 || !strings.Contains(body, "check character") {
		t.Errorf("bad GSTIN: %d %s", code, body)
	}
	if code, _ := call(t, ts, "PUT", "/api/entity", `{"gstin":"`+gstin+`","legalName":"x","surprise":1}`); code != 400 {
		t.Error("unknown field accepted")
	}

	code, body := call(t, ts, "PUT", "/api/filing", `{"gstin":"`+gstin+`","filing":{"fy":"2025-26","arn":"AD270425000123A","filedOn":"2025-04-02"}}`)
	if code != 200 || !strings.Contains(body, "AD270425000123A") {
		t.Fatalf("filing: %d %s", code, body)
	}
	if code, _ := call(t, ts, "PUT", "/api/filing", `{"gstin":"`+gstin+`","filing":{"fy":"2025-26","arn":"","filedOn":"2025-04-02"}}`); code != 400 {
		t.Error("filing without ARN accepted")
	}

	// 10 March 2026: covered, but the alert for 2026-27 is on.
	code, body = call(t, ts, "GET", "/api/board?asOf=2026-03-10", "")
	var board struct {
		Rows   []lut.Status `json:"rows"`
		Counts lut.Counts   `json:"counts"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &board) != nil || len(board.Rows) != 1 {
		t.Fatalf("board: %d %s", code, body)
	}
	if board.Rows[0].State != lut.RenewDue || board.Rows[0].DaysLeft != 21 || board.Counts.Amber != 1 {
		t.Errorf("status: %+v", board.Rows[0])
	}
	if code, _ := call(t, ts, "GET", "/api/board?asOf=10-03-2026", ""); code != 400 {
		t.Error("bad asOf accepted")
	}

	// The pack defaults to the coming year.
	code, body = call(t, ts, "GET", "/api/pack?gstin="+gstin+"&on=2026-03-10", "")
	var pack lut.Pack
	if code != 200 || json.Unmarshal([]byte(body), &pack) != nil {
		t.Fatalf("pack: %d %s", code, body)
	}
	if !strings.Contains(body, `"issues":[]`) {
		t.Error("a pack with no issues must send an empty list, not null")
	}
	if pack.FY != 2026 || !pack.Ready || pack.Prior == nil || pack.Prior.ARN != "AD270425000123A" {
		t.Errorf("pack: fy %s ready %v prior %+v issues %+v", pack.FY, pack.Ready, pack.Prior, pack.Issues)
	}
	code, body = call(t, ts, "GET", "/api/pack.txt?gstin="+gstin+"&fy=2026-27&on=2026-03-10", "")
	if code != 200 || !strings.Contains(body, "RFD-11 LETTER OF UNDERTAKING") {
		t.Errorf("pack text: %d", code)
	}
	if code, _ := call(t, ts, "GET", "/api/pack?gstin=29AAGCB7383J1Z4", ""); code != 404 {
		t.Errorf("unknown pack = %d", code)
	}
	if code, _ := call(t, ts, "GET", "/api/pack?gstin="+gstin+"&fy=nonsense", ""); code != 400 {
		t.Errorf("bad fy = %d", code)
	}

	// Invoices in April before the new LUT is filed are exposed.
	code, body = call(t, ts, "POST", "/api/exposure", `{"gstin":"`+gstin+`","defaultRate":"18","invoices":"EXP/1,2026-03-30,100000\nEXP/2,2026-04-02,100000\nEXP/3,bad,1"}`)
	var x struct {
		lut.Exposure
		Warnings []string `json:"warnings"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &x) != nil {
		t.Fatalf("exposure: %d %s", code, body)
	}
	if x.UncoveredCount != 1 || x.UncoveredIGST != 1800000 || len(x.Warnings) != 1 {
		t.Errorf("exposure: %+v", x)
	}
	if code, _ := call(t, ts, "POST", "/api/exposure", `{"gstin":"`+gstin+`","defaultRate":"abc","invoices":""}`); code != 400 {
		t.Error("bad default rate accepted")
	}

	// File the new LUT; the April invoice after it is covered.
	call(t, ts, "PUT", "/api/filing", `{"gstin":"`+gstin+`","filing":{"fy":"2026-27","arn":"AD270326000999C","filedOn":"2026-03-20"}}`)
	_, body = call(t, ts, "POST", "/api/exposure", `{"gstin":"`+gstin+`","defaultRate":"18","invoices":"EXP/2,2026-04-02,100000"}`)
	if !strings.Contains(body, `"uncoveredCount":0`) {
		t.Errorf("after renewal: %s", body)
	}

	code, body = call(t, ts, "GET", "/api/calendar.ics", "")
	if code != 200 || !strings.Contains(body, "BEGIN:VCALENDAR") || !strings.Contains(body, gstin) {
		t.Errorf("calendar: %d", code)
	}

	if code, _ := call(t, ts, "PUT", "/api/settings", `{"alertDays":0,"defaultRate":"18"}`); code != 400 {
		t.Error("zero alert days accepted")
	}
	if code, body := call(t, ts, "PUT", "/api/settings", `{"alertDays":45,"defaultRate":"5"}`); code != 200 || !strings.Contains(body, `"alertDays":45`) {
		t.Errorf("settings: %d %s", code, body)
	}

	// The file on disk holds everything and is private to its owner.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v", info.Mode().Perm())
	}
	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *lut.Register) {
		if len(r.Entities) != 1 || len(r.Entities[0].Filings) != 2 || r.Settings.AlertDays != 45 {
			t.Errorf("reloaded: %+v", r)
		}
	})

	if code, _ := call(t, ts, "DELETE", "/api/filing?gstin="+gstin+"&fy=2026-27", ""); code != 200 {
		t.Error("delete filing")
	}
	if code, _ := call(t, ts, "DELETE", "/api/filing?gstin="+gstin+"&fy=2026-27", ""); code != 404 {
		t.Error("second delete should 404")
	}
	if code, _ := call(t, ts, "DELETE", "/api/entity?gstin="+gstin, ""); code != 200 {
		t.Error("delete entity")
	}
	if code, _ := call(t, ts, "DELETE", "/api/entity?gstin="+gstin, ""); code != 404 {
		t.Error("second entity delete should 404")
	}
}

func TestStoreMissingAndRubbish(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Error("opening created the file")
	}
	store.Read(func(r *lut.Register) {
		if r.Settings.AlertDays != lut.DefaultAlertDays {
			t.Error("defaults not applied")
		}
	})
	if err := store.Write(func(r *lut.Register) error { return errors.New("refused") }); err == nil {
		t.Error("failed write reported success")
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Error("a refused write saved the file")
	}

	bad := filepath.Join(dir, "bad.json")
	os.WriteFile(bad, []byte("not json"), 0o600)
	if _, err := OpenStore(bad); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("rubbish file: %v", err)
	}
	empty := filepath.Join(dir, "empty.json")
	os.WriteFile(empty, nil, 0o600)
	if _, err := OpenStore(empty); err != nil {
		t.Errorf("empty file: %v", err)
	}
}

func TestSecurityHeaders(t *testing.T) {
	ts, _ := newTestServer(t)
	resp, err := http.Get(ts.URL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "Cache-Control": "no-store", "Referrer-Policy": "no-referrer"} {
		if resp.Header.Get(k) != v {
			t.Errorf("%s = %q", k, resp.Header.Get(k))
		}
	}
}

// The example shown in the empty invoice box must be one the tool accepts.
func TestTheInvoicePlaceholderIsReadable(t *testing.T) {
	page, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(page), `id="i-text"`)
	_, after, _ = strings.Cut(after, `placeholder="`)
	example, _, _ := strings.Cut(after, `"`)
	invoices, warnings, err := lut.ParseInvoices(example, 1800)
	if err != nil || len(warnings) != 0 || len(invoices) != 1 || invoices[0].Value != 45000000 {
		t.Errorf("%q gave %+v, %v, %v", example, invoices, warnings, err)
	}
}
