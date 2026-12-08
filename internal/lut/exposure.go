package lut

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// Invoice is one export invoice to test against the LUT history.
type Invoice struct {
	Number string `json:"number"`
	Date   Date   `json:"date"`
	Value  Money  `json:"value"`  // taxable value, paise
	RateBP int64  `json:"rateBp"` // IGST rate, basis points
}

// InvoiceCheck is the verdict on one invoice.
type InvoiceCheck struct {
	Invoice
	Covered bool   `json:"covered"`
	FY      FY     `json:"fy"`
	ARN     string `json:"arn"`
	Reason  string `json:"reason"`
	IGST    Money  `json:"igst"`    // IGST the invoice would carry at its rate
	Exposed Money  `json:"exposed"` // the same, if no LUT covers it; else 0
}

// Exposure is the whole check.
type Exposure struct {
	GSTIN          string            `json:"gstin"`
	Rows           []InvoiceCheck    `json:"rows"`
	CoveredCount   int               `json:"coveredCount"`
	CoveredValue   Money             `json:"coveredValue"`
	UncoveredCount int               `json:"uncoveredCount"`
	UncoveredValue Money             `json:"uncoveredValue"`
	UncoveredIGST  Money             `json:"uncoveredIgst"`
	Text           map[string]string `json:"text"` // the money totals, formatted
}

// CheckInvoices says, for each invoice, whether an LUT covered it on its date
// and, if not, how much IGST it should have carried.
func (e Entity) CheckInvoices(invoices []Invoice) Exposure {
	out := Exposure{GSTIN: e.GSTIN, Rows: make([]InvoiceCheck, 0, len(invoices))}
	for _, inv := range invoices {
		row := InvoiceCheck{Invoice: inv, FY: FYOf(inv.Date), IGST: ApplyRate(inv.Value, inv.RateBP)}
		switch f, ok := e.CoverOn(inv.Date); {
		case e.Prosecuted:
			row.Reason = "An LUT is not available to this person (eligibility declaration); a bond or IGST payment was needed."
		case ok:
			row.Covered, row.ARN = true, f.ARN
			row.Reason = fmt.Sprintf("Covered by the %s LUT, ARN %s, filed %s.", f.FY, f.ARN, f.FiledOn)
		default:
			if f, filed := e.FilingFor(row.FY); filed {
				row.Reason = fmt.Sprintf("Dated before the %s LUT was filed on %s.", row.FY, f.FiledOn)
			} else {
				row.Reason = fmt.Sprintf("No LUT for %s on record.", row.FY)
			}
		}
		if row.Covered {
			out.CoveredCount++
			out.CoveredValue += inv.Value
		} else {
			row.Exposed = row.IGST
			out.UncoveredCount++
			out.UncoveredValue += inv.Value
			out.UncoveredIGST += row.IGST
		}
		out.Rows = append(out.Rows, row)
	}
	out.Text = map[string]string{
		"coveredValue":   out.CoveredValue.String(),
		"uncoveredValue": out.UncoveredValue.String(),
		"uncoveredIgst":  out.UncoveredIGST.String(),
	}
	return out
}

// ParseInvoices reads one invoice per line: number, date (YYYY-MM-DD),
// taxable value in rupees, and optionally the IGST rate in per cent. A
// header line and blank lines are skipped; any other bad line is reported by
// its number and left out, so one typo does not throw away the rest.
func ParseInvoices(text string, defaultRateBP int64) ([]Invoice, []string, error) {
	reader := csv.NewReader(strings.NewReader(text))
	if strings.Contains(text, "\t") {
		reader.Comma = '\t' // pasted straight from a spreadsheet
	}
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	var invoices []Invoice
	warnings := []string{}
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("the invoice list could not be read: %w", err)
		}
		lineNo, _ := reader.FieldPos(0) // the real line: the reader skips blank ones
		if len(record) == 0 || (len(record) == 1 && strings.TrimSpace(record[0]) == "") {
			continue
		}
		if lineNo == 1 && len(record) >= 3 && isHeader(record) {
			continue
		}
		if len(record) < 3 {
			warnings = append(warnings, fmt.Sprintf("line %d: needs at least invoice number, date and value", lineNo))
			continue
		}
		// 4,50,000 written unquoted splits into columns "4", "50", "000". Three
		// bare digits in the rate column, or a fifth column, is that mistake,
		// never a real IGST rate, so the line is refused rather than misread.
		if len(record) > 4 || (len(record) == 4 && threeDigits(record[3])) {
			warnings = append(warnings, fmt.Sprintf("line %d: too many columns; an amount like 4,50,000 must be in quotes or written 450000", lineNo))
			continue
		}
		inv := Invoice{Number: strings.TrimSpace(record[0]), RateBP: defaultRateBP}
		if inv.Number == "" {
			warnings = append(warnings, fmt.Sprintf("line %d: the invoice number is blank", lineNo))
			continue
		}
		if inv.Date, err = ParseDate(record[1]); err != nil || inv.Date.IsZero() {
			warnings = append(warnings, fmt.Sprintf("line %d: %q is not a date in the form YYYY-MM-DD", lineNo, record[1]))
			continue
		}
		if inv.Value, err = ParseRupees(record[2]); err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v", lineNo, err))
			continue
		}
		if len(record) > 3 && strings.TrimSpace(record[3]) != "" {
			if inv.RateBP, err = ParseRatePercent(record[3]); err != nil {
				warnings = append(warnings, fmt.Sprintf("line %d: %v", lineNo, err))
				continue
			}
		}
		invoices = append(invoices, inv)
	}
	return invoices, warnings, nil
}

// isHeader is true for a first line whose date and value columns are both
// words rather than data, so a mistyped first invoice is still reported.
func isHeader(record []string) bool {
	_, dateErr := ParseDate(record[1])
	_, valueErr := ParseRupees(record[2])
	return dateErr != nil && valueErr != nil
}

func threeDigits(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) == 3 && strings.Trim(s, "0123456789") == ""
}
