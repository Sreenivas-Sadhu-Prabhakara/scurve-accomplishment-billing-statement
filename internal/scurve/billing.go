package scurve

import (
	"fmt"
	"sort"
)

// A progress billing is a claim for payment on a government contract,
// documented for the Commission on Audit. The run of billings is therefore
// append-only: there is no edit and no delete. A billing that was wrong is not
// changed — a new billing is recorded that supersedes it, visibly, and the
// superseded one stays in the file. Every total shown is derived by reading the
// billings back, never stored as a running figure that could drift.
//
// Each billing carries its own snapshot of the bill-of-quantities lines it
// billed — the item number, the contract quantity and the unit price as they
// stood when it was recorded — and of the governing figures (retention, release
// point, advance). So editing the live bill of quantities later, to fix a typo
// or to reflect a variation, never rewrites a figure already claimed. This is
// the one defence against a limit being quietly relaxed after the fact.

// Billing is one recorded progress billing. It is immutable once appended.
type Billing struct {
	Seq          int           `json:"seq"`          // record order, assigned on append
	PeriodNo     int           `json:"periodNo"`     // the progress-billing number
	RecordedOn   Date          `json:"recordedOn"`   // when this entry was recorded
	PeriodEnding Date          `json:"periodEnding"` // the as-of date of the work claimed
	Lines        []BillingLine `json:"lines"`        // snapshot of the BOQ, with work done to date

	// Governing figures, snapshotted at record time.
	RetentionBips             int      `json:"retentionBips"`
	RetentionReleaseAtBips    int      `json:"retentionReleaseAtBips"`
	AdvanceAmount             Centavos `json:"advanceAmount"`
	ContinueRetentionBeyond50 bool     `json:"continueRetentionBeyond50"`

	OtherDeductions     Centavos `json:"otherDeductions"`
	OtherDeductionsNote string   `json:"otherDeductionsNote"`

	Supersedes int    `json:"supersedes"` // Seq of the billing this corrects, or 0
	Note       string `json:"note"`
}

// BillingLine is a snapshot of one bill-of-quantities line inside a billing,
// with the cumulative quantity of that work done to the end of the period.
type BillingLine struct {
	ItemID        int        `json:"itemId"`
	ItemNo        string     `json:"itemNo"`
	Description   string     `json:"description"`
	Unit          string     `json:"unit"`
	ContractQty   Milliunits `json:"contractQty"`
	UnitPrice     Centavos   `json:"unitPrice"`
	CumulativeQty Milliunits `json:"cumulativeQty"`
}

func (ln BillingLine) Amount() Centavos { return ValueOf(ln.ContractQty, ln.UnitPrice) }

// ValueToDate is the peso value of the work done on this line to the end of the
// period: the cumulative quantity (never read above the contract quantity) at
// the unit price.
func (ln BillingLine) ValueToDate() Centavos {
	q := ln.CumulativeQty
	if q > ln.ContractQty {
		q = ln.ContractQty
	}
	return ValueOf(q, ln.UnitPrice)
}

// BillingInput is what the caller supplies to record a billing. The snapshot of
// the lines and the governing figures is taken from the live register, not from
// the caller, so a billing always reflects the bill of quantities as it stood.
type BillingInput struct {
	PeriodNo                  int
	RecordedOn                Date
	PeriodEnding              Date
	Cumulative                map[int]Milliunits // item id -> cumulative quantity to date
	ContinueRetentionBeyond50 bool
	OtherDeductions           Centavos
	OtherDeductionsNote       string
	Note                      string
	Supersedes                int
}

// ActiveBillings returns the billings that are current — those not superseded by
// a later correction — sorted by period number. These are the ones every total
// and the S-curve are read from. The superseded ones stay in the file but are
// not counted.
func (r *Register) ActiveBillings() []Billing {
	superseded := map[int]bool{}
	for _, b := range r.Billings {
		if b.Supersedes != 0 {
			superseded[b.Supersedes] = true
		}
	}
	out := make([]Billing, 0, len(r.Billings))
	for _, b := range r.Billings {
		if !superseded[b.Seq] {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PeriodNo != out[j].PeriodNo {
			return out[i].PeriodNo < out[j].PeriodNo
		}
		return out[i].Seq < out[j].Seq
	})
	return out
}

// findBillingBySeq returns the billing with the given Seq.
func (r *Register) findBillingBySeq(seq int) (Billing, bool) {
	for _, b := range r.Billings {
		if b.Seq == seq {
			return b, true
		}
	}
	return Billing{}, false
}

// activeBillingForPeriod returns the current billing for a period number, if any.
func (r *Register) activeBillingForPeriod(periodNo int) (Billing, bool) {
	for _, b := range r.ActiveBillings() {
		if b.PeriodNo == periodNo {
			return b, true
		}
	}
	return Billing{}, false
}

// AppendBilling records a progress billing. It snapshots the bill of quantities
// and the governing figures from the live register, refuses an over-run (a
// cumulative quantity above the contract quantity, which needs a variation
// order this tool does not issue), and enforces the append-only rule: a period
// that already has a current billing can only be re-billed by a correction that
// supersedes it.
func (r *Register) AppendBilling(in BillingInput) (Billing, error) {
	if in.PeriodNo < 1 || in.PeriodNo > MaxPeriodNo {
		return Billing{}, fmt.Errorf("the progress-billing number must be between 1 and %d", MaxPeriodNo)
	}
	if len(r.Items) == 0 {
		return Billing{}, fmt.Errorf("add the bill of quantities before recording a billing")
	}
	if len(r.Billings) >= MaxBillings {
		return Billing{}, fmt.Errorf("this tool holds at most %d billings", MaxBillings)
	}
	if in.OtherDeductions < 0 {
		return Billing{}, fmt.Errorf("an other-deduction cannot be negative")
	}
	if len(in.OtherDeductionsNote) > MaxTextLen || len(in.Note) > MaxTextLen {
		return Billing{}, fmt.Errorf("a note is too long")
	}

	// A correction must name an existing current billing for the same period.
	if in.Supersedes != 0 {
		target, ok := r.findBillingBySeq(in.Supersedes)
		if !ok {
			return Billing{}, fmt.Errorf("no billing #%d to correct", in.Supersedes)
		}
		if target.PeriodNo != in.PeriodNo {
			return Billing{}, fmt.Errorf("billing #%d is for period %d, not period %d", in.Supersedes, target.PeriodNo, in.PeriodNo)
		}
		for _, b := range r.Billings {
			if b.Supersedes == in.Supersedes {
				return Billing{}, fmt.Errorf("billing #%d has already been corrected by #%d", in.Supersedes, b.Seq)
			}
		}
	} else if existing, ok := r.activeBillingForPeriod(in.PeriodNo); ok {
		return Billing{}, fmt.Errorf("period %d already has billing #%d — record a correction that supersedes it", in.PeriodNo, existing.Seq)
	}

	// Snapshot every bill-of-quantities line with its cumulative quantity.
	lines := make([]BillingLine, 0, len(r.Items))
	for _, it := range r.Items {
		cum := in.Cumulative[it.ID]
		if cum < 0 {
			return Billing{}, fmt.Errorf("the cumulative quantity for item %s cannot be negative", it.ItemNo)
		}
		if cum > it.ContractQty {
			return Billing{}, fmt.Errorf("item %s: %s done is above the contract quantity %s — a quantity over-run needs a variation order, which this tool does not issue; raise the contract quantity on the bill of quantities first",
				it.ItemNo, FormatQty(cum), FormatQty(it.ContractQty))
		}
		lines = append(lines, BillingLine{
			ItemID:        it.ID,
			ItemNo:        it.ItemNo,
			Description:   it.Description,
			Unit:          it.Unit,
			ContractQty:   it.ContractQty,
			UnitPrice:     it.UnitPrice,
			CumulativeQty: cum,
		})
	}

	b := Billing{
		Seq:                       r.NextSeq,
		PeriodNo:                  in.PeriodNo,
		RecordedOn:                in.RecordedOn,
		PeriodEnding:              in.PeriodEnding,
		Lines:                     lines,
		RetentionBips:             r.Project.RetentionBips,
		RetentionReleaseAtBips:    r.Project.RetentionReleaseAtBips,
		AdvanceAmount:             r.Project.AdvanceAmount,
		ContinueRetentionBeyond50: in.ContinueRetentionBeyond50,
		OtherDeductions:           in.OtherDeductions,
		OtherDeductionsNote:       in.OtherDeductionsNote,
		Supersedes:                in.Supersedes,
		Note:                      in.Note,
	}
	r.NextSeq++
	r.Billings = append(r.Billings, b)
	return b, nil
}

// --- derived figures for one billing -------------------------------------

// ContractAmount of a billing is the sum of its snapshot line amounts.
func (b Billing) ContractAmount() Centavos {
	var t Centavos
	for _, ln := range b.Lines {
		t += ln.Amount()
	}
	return t
}

// CumulativeValue is the peso value of all work done to the end of this
// billing's period.
func (b Billing) CumulativeValue() Centavos {
	var t Centavos
	for _, ln := range b.Lines {
		t += ln.ValueToDate()
	}
	return t
}

// CumulativeRecoupment is the advance payment recovered to date: the advance
// scaled by the proportion of the contract value done, never more than the
// advance itself. When the work reaches 100%, the whole advance has been
// recouped.
func (b Billing) CumulativeRecoupment() Centavos {
	contract := b.ContractAmount()
	rec := ProportionOf(b.AdvanceAmount, b.CumulativeValue(), contract)
	if rec > b.AdvanceAmount {
		rec = b.AdvanceAmount
	}
	if rec < 0 {
		rec = 0
	}
	return rec
}

// CumulativeRetention is the retention withheld to date. Retention accrues on
// the value of work done up to the release point (half the contract by
// default); beyond it, further work is retained only if the operator has said
// this billing is not yet eligible for release (ContinueRetentionBeyond50).
func (b Billing) CumulativeRetention() Centavos {
	value := b.CumulativeValue()
	releaseAt := PercentOf(b.ContractAmount(), b.RetentionReleaseAtBips)
	base := value
	if value > releaseAt && !b.ContinueRetentionBeyond50 {
		base = releaseAt
	}
	return PercentOf(base, b.RetentionBips)
}

// NetEarnedToDate is the value of work done, less the advance recouped and the
// retention withheld, to the end of the period.
func (b Billing) NetEarnedToDate() Centavos {
	return b.CumulativeValue() - b.CumulativeRecoupment() - b.CumulativeRetention()
}

// AccomplishmentBips is the weighted percentage of the contract done to date,
// in basis points, worked out from the peso value of work against the peso
// contract amount — not from summing rounded item weights.
func (b Billing) AccomplishmentBips() int {
	return RatioBips(b.CumulativeValue(), b.ContractAmount())
}
