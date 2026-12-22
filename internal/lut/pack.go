package lut

import (
	"fmt"
	"strings"
)

// Issue is something in the pack that needs attention. A blocking issue means
// the portal form cannot be completed honestly as things stand.
type Issue struct {
	Field    string `json:"field"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

// Pack is everything needed to furnish one RFD-11 LUT on the GST portal.
type Pack struct {
	GSTIN        string     `json:"gstin"`
	LegalName    string     `json:"legalName"`
	TradeName    string     `json:"tradeName"`
	StateCode    string     `json:"stateCode"`
	PAN          string     `json:"pan"`
	Address      string     `json:"address"`
	FY           FY         `json:"fy"`
	Place        string     `json:"place"`
	PreparedOn   Date       `json:"preparedOn"`
	Signatory    Person     `json:"signatory"`
	Witnesses    [2]Witness `json:"witnesses"`
	Prior        *Filing    `json:"prior"`
	Existing     *Filing    `json:"existing"`
	Undertakings []string   `json:"undertakings"`
	Steps        []string   `json:"steps"`
	Issues       []Issue    `json:"issues"`
	Ready        bool       `json:"ready"`
	Text         string     `json:"text"`
}

// Undertakings paraphrases what the LUT binds the exporter to under rule 96A(1)
// of the CGST Rules, 2017. The portal shows its own wording as tick boxes;
// this is the plain-language version to read before ticking them.
//
// The limit for services, "one year or the FEMA period, whichever is later",
// is clause (b) as substituted from 10 July 2024 by Notification No. 12/2024 -
// Central Tax. Before that it was one year.
// Source: https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter10/rule96a_v1.00.html
var Undertakings = []string{
	"to export the goods within three months from the date of the export invoice, or within any further period the Commissioner allows; and, for services, to receive payment in convertible foreign exchange (or in Indian rupees where the RBI permits) within one year from the date of the invoice, or within the period allowed under FEMA including any extension the RBI permits, whichever is later, or within any further period the Commissioner allows;",
	"to observe all the provisions of the GST law and rules in respect of exports made without payment of integrated tax;",
	"to pay the tax due, with interest, within fifteen days after those periods run out, if the goods are not exported or the payment for the services is not received in time.",
}

// BuildPack assembles the RFD-11 pack for fy, as prepared on preparedOn.
func (e Entity) BuildPack(fy FY, preparedOn Date) Pack {
	p := Pack{
		GSTIN:        e.GSTIN,
		LegalName:    e.LegalName,
		TradeName:    e.TradeName,
		StateCode:    StateCode(e.GSTIN),
		PAN:          PAN(e.GSTIN),
		Address:      e.Address,
		FY:           fy,
		Place:        e.Place,
		PreparedOn:   preparedOn,
		Signatory:    e.Signatory,
		Witnesses:    e.Witnesses,
		Undertakings: Undertakings,
		Issues:       []Issue{},
	}
	if prior, ok := e.FilingFor(fy - 1); ok {
		p.Prior = &prior
	}
	if existing, ok := e.FilingFor(fy); ok {
		p.Existing = &existing
	}
	p.Issues = e.packIssues(fy, p.Existing)
	p.Ready = true
	for _, issue := range p.Issues {
		if issue.Blocking {
			p.Ready = false
		}
	}
	p.Steps = portalSteps(fy)
	p.Text = p.render()
	return p
}

func (e Entity) packIssues(fy FY, existing *Filing) []Issue {
	issues := []Issue{} // never null in JSON: the interface iterates it
	block := func(field, msg string) { issues = append(issues, Issue{field, msg, true}) }
	warn := func(field, msg string) { issues = append(issues, Issue{field, msg, false}) }

	if e.Prosecuted {
		block("eligibility", "The eligibility declaration says this person has been prosecuted where the tax evaded exceeds ₹250 lakh. An LUT is not available; furnish a bond instead.")
	}
	if err := ValidateGSTIN(e.GSTIN); err != nil {
		block("gstin", err.Error())
	}
	if e.LegalName == "" {
		block("legalName", "Legal name is missing.")
	}
	if e.Address == "" {
		warn("address", "Principal place of business is blank. The portal fills it from the registration, but the pack is easier to check with it.")
	}
	if e.Place == "" {
		block("place", "Place of signing is blank. The form asks for it.")
	}
	if e.Signatory.Name == "" {
		block("signatory", "Authorised signatory's name is missing. Only a signatory registered on the GSTIN can sign with DSC or EVC.")
	}
	if e.Signatory.Designation == "" {
		warn("signatory", "Authorised signatory's designation is blank.")
	}
	for i, w := range e.Witnesses {
		n := i + 1
		if w.Name == "" || w.Address == "" || w.Occupation == "" {
			block(fmt.Sprintf("witness%d", n), fmt.Sprintf("Witness %d needs a name, an address and an occupation. RFD-11 asks for two witnesses.", n))
		}
		if w.Name != "" && strings.EqualFold(w.Name, e.Signatory.Name) {
			warn(fmt.Sprintf("witness%d", n), fmt.Sprintf("Witness %d is the signatory. A witness is meant to be someone other than the person signing.", n))
		}
	}
	if a, b := e.Witnesses[0].Name, e.Witnesses[1].Name; a != "" && strings.EqualFold(a, b) {
		block("witness2", "Both witnesses have the same name. RFD-11 needs two different witnesses.")
	}
	if existing != nil {
		warn("existing", fmt.Sprintf("An LUT for %s is already on record (ARN %s, filed %s). You need this pack only if you must furnish it again.", fy, existing.ARN, existing.FiledOn.Long()))
	}
	if _, ok := e.FilingFor(fy - 1); !ok && len(e.Filings) > 0 {
		warn("prior", fmt.Sprintf("No LUT for %s is on record here. If one was filed, record its ARN so the pack can refer to it.", fy-1))
	}
	if e.Dormant {
		warn("dormant", "This entity is marked as not exporting.")
	}
	return issues
}

func portalSteps(fy FY) []string {
	return []string{
		"Log in to the GST portal as a registered authorised signatory of this GSTIN.",
		"Open Services > User Services > Furnish Letter of Undertaking (LUT). (Menu names change; check the current portal.)",
		fmt.Sprintf("Select the financial year %s.", fy),
		"If the form asks about an LUT for the previous year, give the reference in this pack.",
		"Tick each undertaking after reading it.",
		"Enter both witnesses' name, address and occupation exactly as in section 4 of this pack.",
		"Enter the place, then sign and file with DSC or EVC.",
		"Download the acknowledgement and record its ARN and date in this tool. The ARN is your proof of filing.",
	}
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "[missing]"
	}
	return s
}

// render writes the pack as plain text to keep, print or paste from.
func (p Pack) render() string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }

	line("RFD-11 LETTER OF UNDERTAKING: SUBMISSION PACK")
	line("Export of goods or services without payment of integrated tax")
	line("Financial year %s (1 April %d to 31 March %d)", p.FY, int(p.FY), int(p.FY)+1)
	line("Prepared on %s with LUT Autopilot (Open MSME). Nothing has been filed.", orDash(p.PreparedOn.Long()))
	line("")
	if p.Ready {
		line("STATUS: ready to file. Every field the form needs is filled in.")
	} else {
		line("STATUS: NOT READY. Fix the items marked BLOCKING first.")
	}
	for _, issue := range p.Issues {
		tag := "note"
		if issue.Blocking {
			tag = "BLOCKING"
		}
		line("  - [%s] %s", tag, issue.Message)
	}
	line("")
	line("1. REGISTERED PERSON")
	line("   GSTIN            %s", orDash(p.GSTIN))
	line("   Legal name       %s", orDash(p.LegalName))
	if p.TradeName != "" {
		line("   Trade name       %s", p.TradeName)
	}
	line("   PAN              %s", orDash(p.PAN))
	line("   State code       %s", orDash(p.StateCode))
	line("   Address          %s", orDash(p.Address))
	line("")
	line("2. PREVIOUS YEAR'S LUT")
	if p.Prior != nil {
		line("   Financial year   %s", p.Prior.FY)
		line("   ARN              %s", p.Prior.ARN)
		line("   Filed on         %s", p.Prior.FiledOn.Long())
	} else {
		line("   None on record for %s. If this is the first LUT, say so where the form asks.", p.FY-1)
	}
	line("")
	line("3. THE UNDERTAKING (plain-language reading of rule 96A(1), CGST Rules 2017)")
	line("   I/We, %s (GSTIN %s), undertake:", orDash(p.LegalName), orDash(p.GSTIN))
	for i, u := range p.Undertakings {
		line("   (%c) %s", 'a'+i, u)
	}
	line("   The portal shows the exact statutory wording as tick boxes. Read it there before ticking.")
	line("")
	line("4. WITNESSES")
	for i, w := range p.Witnesses {
		line("   Witness %d", i+1)
		line("     Name           %s", orDash(w.Name))
		line("     Address        %s", orDash(w.Address))
		line("     Occupation     %s", orDash(w.Occupation))
	}
	line("")
	line("5. SIGNATURE")
	line("   Authorised signatory  %s", orDash(p.Signatory.Name))
	line("   Designation           %s", orDash(p.Signatory.Designation))
	line("   Place                 %s", orDash(p.Place))
	line("   Date                  the day you file (the portal stamps it)")
	line("   Sign with             DSC or EVC")
	line("")
	line("6. ON THE PORTAL")
	for i, s := range p.Steps {
		line("   %d. %s", i+1, s)
	}
	line("")
	line("7. AFTER FILING")
	line("   The LUT covers exports from the day it is furnished to 31 March %d.", int(p.FY)+1)
	line("   An export invoice dated before the ARN date is not covered by it.")
	line("   Rule 46 of the CGST Rules wants each export invoice under it endorsed, usually as:")
	line("   \"SUPPLY MEANT FOR EXPORT UNDER LETTER OF UNDERTAKING WITHOUT PAYMENT OF INTEGRATED TAX\"")
	line("   (check the current wording, and the SEZ variant if you supply to an SEZ).")
	line("")
	line("Planning aid only, not legal advice. Confirm current rules on the GST portal and with your jurisdictional officer.")
	return b.String()
}
