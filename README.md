# LUT Autopilot (annual RFD-11 pack)

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free open-source tools for micro and small businesses in India and the Philippines.

**Explainer:** https://sreenivas-sadhu-prabhakara.github.io/lut-autopilot-annual-rfd-11-pack/

## What it does

An exporter's Letter of Undertaking (LUT, FORM GST RFD-11) lets it export without paying IGST. Each LUT covers one GSTIN for one financial year. If nobody furnishes the next one, every export invoice from 1 April has to carry IGST, and that cash is stuck until a refund comes through. This tool:

- **Tracks each GSTIN's LUT history:** financial year, ARN and filing date. The GSTIN check character is verified on entry.
- **Gives a status for any day:** covered, renewal due, renewed, lapsed, missing, not exporting, or not eligible (bond needed). An LUT counts only from the day it was filed.
- **Alerts in March:** amber from 1 March (configurable), red in the last seven days, with an alert bar. It can also export an `.ics` calendar with the alert and 31 March for each registration for the next three years.
- **Builds the RFD-11 submission pack:** registered person, previous year's ARN, a plain-language reading of the undertakings, two witnesses (name, address, occupation), signatory, place and portal steps. It checks for gaps first: a missing witness or signatory, or identical witnesses, blocks the pack. You can copy it or download it as `.txt`.
- **Checks export invoices for cover:** paste invoices (number, date, taxable value, IGST rate), comma- or tab-separated. Each one is marked covered or not, with the reason, and it totals the IGST the uncovered ones should have carried. Money is in integer paise, rounded half up per invoice.

It is a single Go binary with an embedded local web UI and one JSON data file. It uses only the standard library, makes no network calls and files nothing.

## Who it's for

First-time and small GST-registered exporters, of goods or services, and the part-time accountants who file for them. That includes exporters with registrations in several states, since each GSTIN files its own LUT.

## The named rules it implements

| Rule | What the tool does with it |
|---|---|
| IGST Act 2017, section 16: export is a zero-rated supply; export without paying IGST under bond or LUT | The premise. Status means "can we invoice an export without IGST today?" |
| CGST Rules 2017, rule 96A: bond or LUT in FORM GST RFD-11, furnished *prior to export* | Cover starts on the filing date. Invoices dated earlier are flagged as uncovered. |
| [Rule 96A(1)](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter10/rule96a_v1.00.html): pay tax plus interest, within 15 days after the limit. Goods: not exported within 3 months of the invoice. Services: payment not received within 1 year or the FEMA period with any extension, whichever is later (**from 10 July 2024**, Notification No. 12/2024–Central Tax; 1 year before that). For services invoiced from 1 October 2026 the FEMA period is 9 months, or 12 if invoiced or settled in rupees ([FEMA 23(R)/2026-RB, regulation 5(1)](https://www.rbi.org.in/scripts/BS_FemaNotifications.aspx?Id=13277), read 22 December 2026), so 1 year is the limit unless the bank has extended it. The Commissioner may allow more time | Restated in plain language in the pack's undertaking section. |
| Notification No. 37/2017–Central Tax (4 Oct 2017): LUT valid for the financial year it is tendered in; not available to persons prosecuted where tax evaded exceeds ₹250 lakh | 31 March boundary; March alert; eligibility checkbox shows "bond needed" and blocks the pack. *Check current rules.* |
| CGST Rules, rule 46: export invoice endorsement for supplies under bond or LUT | The pack quotes the usual endorsement wording. *Check current wording.* |
| GSTIN structure: state code, PAN, entity number, check character | Shape and base-36 check character validated. Verified against the published sample `27AAPFU0939F1ZV`. |

## Install and run

Go 1.25 or later:

```sh
git clone https://github.com/Sreenivas-Sadhu-Prabhakara/lut-autopilot-annual-rfd-11-pack
cd lut-autopilot-annual-rfd-11-pack
go build -o lut-autopilot-annual-rfd-11-pack .
./lut-autopilot-annual-rfd-11-pack            # http://127.0.0.1:8080
./lut-autopilot-annual-rfd-11-pack -addr 127.0.0.1:8163 -data ~/lut.json

gofmt -l . && go vet ./... && go test ./...   # checks
```

Layout: `main.go` (flags), `server.go` (JSON API and embedded `web/`), `store.go` (one JSON file, atomic write, mode 0600), `internal/lut/` (pure logic and tests), `docs/` (Pages explainer).

## Scope and accuracy

- **Planning aid, not legal advice, not a filing service.** It does not log in to the GST portal, check whether a GSTIN is active, or submit anything. You paste the pack into the portal and record the ARN you get back.
- **The undertaking text is a plain-language reading** of rule 96A(1), not the statutory form wording. The portal's tick boxes govern.
- **Marked "check current rules":** the portal menu path, the rule 46 endorsement wording and the ₹250 lakh eligibility threshold. They are stated as we understand them. Menus and wording change.
- **No IGST rates are built in.** The rate for each invoice is yours. The default (18%) is a placeholder you can change in Settings, labelled "check your HSN/SAC rate".
- **Same-day filing counts as cover.** An invoice dated the same day as the LUT filing is treated as covered. If the timing matters, keep the acknowledgement's timestamp.
- **Not tracked:** the per-shipment rule 96A deadlines (3 months for goods; 1 year or the FEMA period, whichever is later, for services), refund claims, bonds and bank guarantees, and what to do about an invoice raised without cover. That last one is your accountant's call.
- **Judgement calls made in this build:** an LUT for a year may be recorded as filed up to 90 days before that year starts, since some exporters file in March. The alert defaults to 30 days before 31 March, which is 1 March. "Red" means the last seven days.
- **Data stays local:** one JSON file holding GSTINs, signatory and witness names and addresses, and ARNs. Do not commit it. `*-data.json` is git-ignored.

MIT licensed.
