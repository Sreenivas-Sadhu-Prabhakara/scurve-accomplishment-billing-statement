package scurve

import (
	"fmt"
	"strings"
)

// Register is the whole of a project's data: the contract settings, the bill of
// quantities, and the append-only run of progress billings. One register is one
// contract. It is the single JSON document the store reads and writes.
type Register struct {
	Project    Project   `json:"project"`
	Items      []BOQItem `json:"items"`
	Billings   []Billing `json:"billings"`
	NextItemID int       `json:"nextItemId"`
	NextSeq    int       `json:"nextSeq"`
}

// Project holds the contract and the editable figures. The figures default to
// the law-check values but follow the specific contract once set.
type Project struct {
	Name           string `json:"name"`
	ContractID     string `json:"contractId"`
	Contractor     string `json:"contractor"`
	Agency         string `json:"agency"`
	Government     bool   `json:"government"`
	AdvertisedDate Date   `json:"advertisedDate"`
	Currency       string `json:"currency"`

	// Editable figures. Rates are integer basis points.
	RetentionBips          int      `json:"retentionBips"`
	RetentionReleaseAtBips int      `json:"retentionReleaseAtBips"`
	AdvanceAmount          Centavos `json:"advanceAmount"`
	WarrantyBips           int      `json:"warrantyBips"` // unsettled in the law check; 0 = not set

	// Confirmed is the operator's statement that the figures above have been
	// checked against this contract. Until it is set, every billing and export
	// is stamped DRAFT and must not be filed.
	Confirmed bool `json:"confirmed"`

	PlannedCurve []PlannedPoint `json:"plannedCurve"`
}

// PlannedPoint is one point on the planned S-curve: the cumulative
// accomplishment the programme of work expects by the end of a period.
type PlannedPoint struct {
	PeriodNo    int    `json:"periodNo"`
	Label       string `json:"label"`
	PlannedBips int    `json:"plannedBips"` // of 10000 = 100%
}

// New returns an empty register with the law-check defaults in place. Nothing
// is confirmed and nothing is billed; an empty register is a blank contract.
func New() *Register {
	return &Register{
		Project: Project{
			Currency:               "PHP",
			Government:             true,
			RetentionBips:          RetentionBips,
			RetentionReleaseAtBips: RetentionReleaseAtBips,
			PlannedCurve:           []PlannedPoint{},
		},
		Items:      []BOQItem{},
		Billings:   []Billing{},
		NextItemID: 1,
		NextSeq:    1,
	}
}

// Normalise fills in anything a hand-edited or older data file left out, so the
// rest of the code can assume the invariants hold.
func (r *Register) Normalise() {
	if r.Items == nil {
		r.Items = []BOQItem{}
	}
	if r.Billings == nil {
		r.Billings = []Billing{}
	}
	if r.Project.PlannedCurve == nil {
		r.Project.PlannedCurve = []PlannedPoint{}
	}
	if r.Project.Currency == "" {
		r.Project.Currency = "PHP"
	}
	if r.Project.RetentionReleaseAtBips == 0 {
		r.Project.RetentionReleaseAtBips = RetentionReleaseAtBips
	}
	maxID := 0
	for _, it := range r.Items {
		if it.ID > maxID {
			maxID = it.ID
		}
	}
	if r.NextItemID <= maxID {
		r.NextItemID = maxID + 1
	}
	if r.NextItemID < 1 {
		r.NextItemID = 1
	}
	maxSeq := 0
	for _, b := range r.Billings {
		if b.Seq > maxSeq {
			maxSeq = b.Seq
		}
	}
	if r.NextSeq <= maxSeq {
		r.NextSeq = maxSeq + 1
	}
	if r.NextSeq < 1 {
		r.NextSeq = 1
	}
}

// GoverningLaw returns the procurement law for the project and whether it could
// be decided. It cannot be decided for a government project with no
// advertisement date; the interface then asks for the date.
func (r *Register) GoverningLaw() (GoverningLaw, bool) {
	return GoverningLawFor(r.Project.AdvertisedDate, r.Project.Government)
}

// normKey folds a label for duplicate detection: lower case, with spaces and
// punctuation removed, so "B.3(1)" and "b 3 1" are seen as the same item number
// and a look-alike cannot silently become a second line.
func normKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// SaveProject validates and applies a change to the contract settings. It does
// not touch the bill of quantities or the billings.
func (r *Register) SaveProject(p Project) error {
	if n := strings.TrimSpace(p.Name); len(n) > MaxTextLen {
		return fmt.Errorf("the project name is too long")
	}
	for _, f := range []struct {
		name string
		s    string
	}{
		{"project name", p.Name}, {"contract id", p.ContractID},
		{"contractor", p.Contractor}, {"agency", p.Agency},
	} {
		if len(f.s) > MaxTextLen {
			return fmt.Errorf("the %s is too long", f.name)
		}
	}
	if err := checkBips("retention", p.RetentionBips); err != nil {
		return err
	}
	if err := checkBips("retention release point", p.RetentionReleaseAtBips); err != nil {
		return err
	}
	if p.RetentionReleaseAtBips == 0 {
		p.RetentionReleaseAtBips = RetentionReleaseAtBips
	}
	if err := checkBips("warranty security", p.WarrantyBips); err != nil {
		return err
	}
	if p.AdvanceAmount < 0 {
		return fmt.Errorf("the advance payment cannot be negative")
	}
	cur := strings.TrimSpace(p.Currency)
	if cur == "" {
		cur = "PHP"
	}
	if len(cur) > 8 {
		return fmt.Errorf("the currency code is too long")
	}
	p.Currency = cur
	if err := validateCurve(p.PlannedCurve); err != nil {
		return err
	}
	if p.PlannedCurve == nil {
		p.PlannedCurve = []PlannedPoint{}
	}
	r.Project = p
	return nil
}

func checkBips(name string, bips int) error {
	if bips < 0 {
		return fmt.Errorf("the %s rate cannot be negative", name)
	}
	if bips > MaxBips {
		return fmt.Errorf("the %s rate cannot be more than 100 per cent — enter it in per cent, e.g. 10 for ten per cent", name)
	}
	return nil
}
