package lut

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Person is the authorised signatory who signs the LUT with a DSC or EVC.
type Person struct {
	Name        string `json:"name"`
	Designation string `json:"designation"`
}

// Witness is one of the two witnesses RFD-11 asks for.
type Witness struct {
	Name       string `json:"name"`
	Address    string `json:"address"`
	Occupation string `json:"occupation"`
}

// Filing is one LUT furnished on the GST portal: the financial year it was
// furnished for, the ARN on the acknowledgement and the day it was filed.
type Filing struct {
	FY      FY     `json:"fy"`
	ARN     string `json:"arn"`
	FiledOn Date   `json:"filedOn"`
	Note    string `json:"note"`
}

// Entity is one GST registration that exports. An LUT is furnished per
// GSTIN, so an exporter registered in two states is two entities.
type Entity struct {
	GSTIN     string     `json:"gstin"`
	LegalName string     `json:"legalName"`
	TradeName string     `json:"tradeName"`
	Address   string     `json:"address"`
	Place     string     `json:"place"`
	Dormant   bool       `json:"dormant"`
	Signatory Person     `json:"signatory"`
	Witnesses [2]Witness `json:"witnesses"`
	// Prosecuted records the eligibility declaration: a person prosecuted for
	// an offence where the tax evaded exceeds ₹250 lakh cannot use an LUT and
	// must furnish a bond instead.
	Prosecuted bool     `json:"prosecuted"`
	Filings    []Filing `json:"filings"`
}

// Settings are the owner's own choices.
type Settings struct {
	// AlertDays is how many days before 31 March the renewal alert starts.
	// 30 puts it on 1 March.
	AlertDays int `json:"alertDays"`
	// DefaultRate is the IGST rate, in per cent, the invoice check assumes
	// when a row gives none. It is a convenience, not a rate this tool knows.
	DefaultRate string `json:"defaultRate"`
}

// DefaultAlertDays puts the alert on 1 March, a month before the year turns.
const DefaultAlertDays = 30

// DefaultIGSTRate is a placeholder for the invoice check, labelled "check your
// HSN/SAC rate" everywhere it appears.
const DefaultIGSTRate = "18"

// Register is everything the tool stores.
type Register struct {
	Settings Settings `json:"settings"`
	Entities []Entity `json:"entities"`
}

// New is an empty register with default settings.
func New() *Register {
	r := &Register{}
	r.Normalise()
	return r
}

// Normalise fills defaults and puts everything in a stable order.
func (r *Register) Normalise() {
	if r.Settings.AlertDays <= 0 {
		r.Settings.AlertDays = DefaultAlertDays
	}
	if strings.TrimSpace(r.Settings.DefaultRate) == "" {
		r.Settings.DefaultRate = DefaultIGSTRate
	}
	if r.Entities == nil {
		r.Entities = []Entity{}
	}
	for i := range r.Entities {
		r.Entities[i].GSTIN = NormaliseGSTIN(r.Entities[i].GSTIN)
		if r.Entities[i].Filings == nil {
			r.Entities[i].Filings = []Filing{}
		}
		sort.SliceStable(r.Entities[i].Filings, func(a, b int) bool {
			return r.Entities[i].Filings[a].FY > r.Entities[i].Filings[b].FY
		})
	}
	sort.SliceStable(r.Entities, func(a, b int) bool {
		na, nb := strings.ToLower(r.Entities[a].LegalName), strings.ToLower(r.Entities[b].LegalName)
		if na != nb {
			return na < nb
		}
		return r.Entities[a].GSTIN < r.Entities[b].GSTIN
	})
}

// ValidateSettings refuses settings that would make the alert meaningless.
func ValidateSettings(s Settings) error {
	if s.AlertDays < 1 || s.AlertDays > 180 {
		return fmt.Errorf("the alert must start between 1 and 180 days before 31 March, not %d", s.AlertDays)
	}
	if _, err := ParseRatePercent(s.DefaultRate); err != nil {
		return err
	}
	return nil
}

// Find returns the entity with that GSTIN.
func (r *Register) Find(gstin string) (*Entity, bool) {
	gstin = NormaliseGSTIN(gstin)
	for i := range r.Entities {
		if r.Entities[i].GSTIN == gstin {
			return &r.Entities[i], true
		}
	}
	return nil, false
}

// PutEntity adds an entity or updates its details. Filings are never touched
// here: they change only through RecordFiling and RemoveFiling, so editing an
// address cannot wipe out the history of ARNs.
func (r *Register) PutEntity(in Entity) (Entity, error) {
	in.GSTIN = NormaliseGSTIN(in.GSTIN)
	if err := ValidateGSTIN(in.GSTIN); err != nil {
		return Entity{}, err
	}
	in.LegalName = strings.TrimSpace(in.LegalName)
	if in.LegalName == "" {
		return Entity{}, errors.New("the legal name, exactly as on the GST registration, is required")
	}
	trimEntity(&in)

	if existing, ok := r.Find(in.GSTIN); ok {
		in.Filings = existing.Filings
		*existing = in
	} else {
		in.Filings = []Filing{}
		r.Entities = append(r.Entities, in)
	}
	r.Normalise()
	saved, _ := r.Find(in.GSTIN)
	return *saved, nil
}

func trimEntity(e *Entity) {
	e.TradeName = strings.TrimSpace(e.TradeName)
	e.Address = strings.TrimSpace(e.Address)
	e.Place = strings.TrimSpace(e.Place)
	e.Signatory.Name = strings.TrimSpace(e.Signatory.Name)
	e.Signatory.Designation = strings.TrimSpace(e.Signatory.Designation)
	for i := range e.Witnesses {
		e.Witnesses[i].Name = strings.TrimSpace(e.Witnesses[i].Name)
		e.Witnesses[i].Address = strings.TrimSpace(e.Witnesses[i].Address)
		e.Witnesses[i].Occupation = strings.TrimSpace(e.Witnesses[i].Occupation)
	}
}

// RemoveEntity deletes an entity and its history.
func (r *Register) RemoveEntity(gstin string) bool {
	gstin = NormaliseGSTIN(gstin)
	for i := range r.Entities {
		if r.Entities[i].GSTIN == gstin {
			r.Entities = append(r.Entities[:i], r.Entities[i+1:]...)
			return true
		}
	}
	return false
}

// RecordFiling stores the acknowledgement of an LUT furnished for a year,
// replacing any earlier record for the same year.
func (r *Register) RecordFiling(gstin string, f Filing) (Entity, error) {
	e, ok := r.Find(gstin)
	if !ok {
		return Entity{}, fmt.Errorf("no entity with GSTIN %s is on the register", NormaliseGSTIN(gstin))
	}
	f.ARN = strings.ToUpper(strings.Join(strings.Fields(f.ARN), ""))
	f.Note = strings.TrimSpace(f.Note)
	if err := validateFiling(f); err != nil {
		return Entity{}, err
	}
	replaced := false
	for i := range e.Filings {
		if e.Filings[i].FY == f.FY {
			e.Filings[i] = f
			replaced = true
		}
	}
	if !replaced {
		e.Filings = append(e.Filings, f)
	}
	r.Normalise()
	saved, _ := r.Find(gstin)
	return *saved, nil
}

func validateFiling(f Filing) error {
	if f.FY < 2017 {
		return errors.New("choose the financial year the LUT was furnished for")
	}
	if f.ARN == "" {
		return errors.New("the ARN from the acknowledgement is required: it is the only proof the LUT was furnished")
	}
	for _, c := range f.ARN {
		if !(c >= '0' && c <= '9' || c >= 'A' && c <= 'Z') {
			return fmt.Errorf("%q is not an ARN: letters and digits only", f.ARN)
		}
	}
	if len(f.ARN) < 10 || len(f.ARN) > 20 {
		return fmt.Errorf("%q does not look like a GST ARN (they are about fifteen characters)", f.ARN)
	}
	if f.FiledOn.IsZero() {
		return errors.New("the date the LUT was filed is required: exports before that date are not covered")
	}
	if f.FiledOn.After(f.FY.End()) {
		return fmt.Errorf("an LUT filed on %s cannot be for %s, which ended on %s", f.FiledOn, f.FY, f.FY.End())
	}
	if f.FiledOn.Before(f.FY.Start().AddDays(-90)) {
		return fmt.Errorf("an LUT filed on %s is too early to be for %s", f.FiledOn, f.FY)
	}
	return nil
}

// RemoveFiling deletes the record for one year.
func (r *Register) RemoveFiling(gstin string, fy FY) bool {
	e, ok := r.Find(gstin)
	if !ok {
		return false
	}
	for i := range e.Filings {
		if e.Filings[i].FY == fy {
			e.Filings = append(e.Filings[:i], e.Filings[i+1:]...)
			return true
		}
	}
	return false
}

// FilingFor is the LUT on record for a financial year, if any.
func (e Entity) FilingFor(fy FY) (Filing, bool) {
	for _, f := range e.Filings {
		if f.FY == fy {
			return f, true
		}
	}
	return Filing{}, false
}

// CoverOn is the LUT that covers an export on day d: one furnished for the
// financial year d falls in, filed on or before d. An LUT has effect only
// from when it is furnished, because rule 96A wants it "prior to export".
func (e Entity) CoverOn(d Date) (Filing, bool) {
	f, ok := e.FilingFor(FYOf(d))
	if !ok || f.FiledOn.After(d) {
		return Filing{}, false
	}
	return f, true
}

// DisplayName is the trade name if there is one, else the legal name.
func (e Entity) DisplayName() string {
	if e.TradeName != "" {
		return e.TradeName
	}
	return e.LegalName
}
