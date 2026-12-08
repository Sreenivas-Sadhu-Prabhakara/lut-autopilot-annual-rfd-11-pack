package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"

	"github.com/sreenivas-sadhu-prabhakara/lut-autopilot-annual-rfd-11-pack/internal/lut"
)

// maxBodyBytes caps every request body; a year of export invoices is far below it.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store. The
// interface is served from the binary and talks to /api on the same loopback
// address; there is no other origin and no outbound request.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/board", s.handleBoard)
	s.mux.HandleFunc("GET /api/pack", s.handlePack)
	s.mux.HandleFunc("GET /api/pack.txt", s.handlePackText)
	s.mux.HandleFunc("GET /api/calendar.ics", s.handleCalendar)
	s.mux.HandleFunc("POST /api/exposure", s.handleExposure)

	s.mux.HandleFunc("PUT /api/entity", s.handlePutEntity)
	s.mux.HandleFunc("DELETE /api/entity", s.handleDeleteEntity)
	s.mux.HandleFunc("PUT /api/filing", s.handlePutFiling)
	s.mux.HandleFunc("DELETE /api/filing", s.handleDeleteFiling)
	s.mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
}

// ---------- reads ----------

type stateResponse struct {
	Today     lut.Date     `json:"today"`
	CurrentFY lut.FY       `json:"currentFy"`
	DataFile  string       `json:"dataFile"`
	Settings  lut.Settings `json:"settings"`
	Entities  []lut.Entity `json:"entities"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	today := lut.Today()
	out := stateResponse{Today: today, CurrentFY: lut.FYOf(today), DataFile: s.store.Path(), Entities: []lut.Entity{}}
	s.store.Read(func(reg *lut.Register) {
		out.Settings = reg.Settings
		out.Entities = append(out.Entities, reg.Entities...)
	})
	writeJSON(w, http.StatusOK, out)
}

type boardResponse struct {
	AsOf   lut.Date     `json:"asOf"`
	FY     lut.FY       `json:"fy"`
	Rows   []lut.Status `json:"rows"`
	Counts lut.Counts   `json:"counts"`
}

func (s *Server) handleBoard(w http.ResponseWriter, r *http.Request) {
	asOf, err := dateParam(r, "asOf")
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	out := boardResponse{AsOf: asOf, FY: lut.FYOf(asOf), Rows: []lut.Status{}}
	s.store.Read(func(reg *lut.Register) { out.Rows = append(out.Rows, reg.Board(asOf)...) })
	out.Counts = lut.Summarise(out.Rows)
	writeJSON(w, http.StatusOK, out)
}

// pack reads gstin, fy (default: the year after today's, the one being
// renewed for) and on (default today).
func (s *Server) pack(r *http.Request) (lut.Pack, error) {
	on, err := dateParam(r, "on")
	if err != nil {
		return lut.Pack{}, err
	}
	fy := lut.FYOf(on) + 1
	if raw := strings.TrimSpace(r.URL.Query().Get("fy")); raw != "" {
		if fy, err = lut.ParseFY(raw); err != nil {
			return lut.Pack{}, err
		}
	}
	var pack lut.Pack
	found := false
	s.store.Read(func(reg *lut.Register) {
		if e, ok := reg.Find(r.URL.Query().Get("gstin")); ok {
			pack, found = e.BuildPack(fy, on), true
		}
	})
	if !found {
		return lut.Pack{}, errNotFound
	}
	return pack, nil
}

var errNotFound = errors.New("no entity with that GSTIN is on the register")

func (s *Server) handlePack(w http.ResponseWriter, r *http.Request) {
	pack, err := s.pack(r)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, pack)
}

func (s *Server) handlePackText(w http.ResponseWriter, r *http.Request) {
	pack, err := s.pack(r)
	if err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rfd-11-pack-%s-%s.txt"`, pack.GSTIN, pack.FY))
	_, _ = io.WriteString(w, pack.Text)
}

func (s *Server) handleCalendar(w http.ResponseWriter, r *http.Request) {
	today := lut.Today()
	var ics string
	s.store.Read(func(reg *lut.Register) { ics = reg.Calendar(lut.FYOf(today), 3, today) })
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="lut-renewals.ics"`)
	_, _ = io.WriteString(w, ics)
}

type exposureRequest struct {
	GSTIN       string `json:"gstin"`
	Invoices    string `json:"invoices"`
	DefaultRate string `json:"defaultRate"`
}

type exposureResponse struct {
	lut.Exposure
	Warnings []string `json:"warnings"`
}

func (s *Server) handleExposure(w http.ResponseWriter, r *http.Request) {
	var in exposureRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	rate, err := lut.ParseRatePercent(in.DefaultRate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	invoices, warnings, err := lut.ParseInvoices(in.Invoices, rate)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var out exposureResponse
	found := false
	s.store.Read(func(reg *lut.Register) {
		if e, ok := reg.Find(in.GSTIN); ok {
			out.Exposure, found = e.CheckInvoices(invoices), true
		}
	})
	if !found {
		writeError(w, http.StatusNotFound, errNotFound)
		return
	}
	out.Warnings = warnings
	writeJSON(w, http.StatusOK, out)
}

// ---------- writes ----------

func (s *Server) handlePutEntity(w http.ResponseWriter, r *http.Request) {
	var in lut.Entity
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved lut.Entity
	if err := s.store.Write(func(reg *lut.Register) error {
		var err error
		saved, err = reg.PutEntity(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteEntity(w http.ResponseWriter, r *http.Request) {
	gstin := lut.NormaliseGSTIN(r.URL.Query().Get("gstin"))
	if err := s.store.Write(func(reg *lut.Register) error {
		if !reg.RemoveEntity(gstin) {
			return errNotFound
		}
		return nil
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": gstin})
}

type filingRequest struct {
	GSTIN  string     `json:"gstin"`
	Filing lut.Filing `json:"filing"`
}

func (s *Server) handlePutFiling(w http.ResponseWriter, r *http.Request) {
	var in filingRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved lut.Entity
	if err := s.store.Write(func(reg *lut.Register) error {
		var err error
		saved, err = reg.RecordFiling(in.GSTIN, in.Filing)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteFiling(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	fy, err := lut.ParseFY(query.Get("fy"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *lut.Register) error {
		if !reg.RemoveFiling(query.Get("gstin"), fy) {
			return fmt.Errorf("no LUT for %s is recorded for that GSTIN", fy)
		}
		return nil
	}); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"removed": fy.String()})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var in lut.Settings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := lut.ValidateSettings(in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(reg *lut.Register) error {
		reg.Settings = in
		reg.Normalise()
		return nil
	}); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.handleState(w, r)
}

// ---------- plumbing ----------

// dateParam reads a day from the query, defaulting to today.
func dateParam(r *http.Request, name string) (lut.Date, error) {
	parsed, err := lut.ParseDate(r.URL.Query().Get(name))
	if err != nil {
		return lut.Date{}, err
	}
	if parsed.IsZero() {
		return lut.Today(), nil
	}
	return parsed, nil
}

func statusFor(err error) int {
	if errors.Is(err, errNotFound) {
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
