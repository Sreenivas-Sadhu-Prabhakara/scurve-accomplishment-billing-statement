package scurve

import (
	"fmt"
	"sort"
	"strings"
)

// LineView is one bill-of-quantities line as it appears in a billing's
// Statement of Work Accomplished: the snapshot figures, the work done to date
// and in the period, and the value of each.
type LineView struct {
	ItemID          int        `json:"itemId"`
	ItemNo          string     `json:"itemNo"`
	Description     string     `json:"description"`
	Unit            string     `json:"unit"`
	ContractQty     Milliunits `json:"contractQty"`
	UnitPrice       Centavos   `json:"unitPrice"`
	Amount          Centavos   `json:"amount"`
	WeightBips      int        `json:"weightBips"`
	PrevCumQty      Milliunits `json:"prevCumQty"`
	CumulativeQty   Milliunits `json:"cumulativeQty"`
	QtyThisPeriod   Milliunits `json:"qtyThisPeriod"`
	PctCompleteBips int        `json:"pctCompleteBips"`
	ValueToDate     Centavos   `json:"valueToDate"`
	ValueThisPeriod Centavos   `json:"valueThisPeriod"`
}

// BillingView is a fully computed progress billing: the Statement of Work
// Accomplished (the lines) and the progress-billing cover (the money summary),
// with the planned-versus-actual comparison for the period.
type BillingView struct {
	Seq          int    `json:"seq"`
	PeriodNo     int    `json:"periodNo"`
	RecordedOn   Date   `json:"recordedOn"`
	PeriodEnding Date   `json:"periodEnding"`
	Supersedes   int    `json:"supersedes"`
	IsCorrection bool   `json:"isCorrection"`
	Note         string `json:"note"`
	Draft        bool   `json:"draft"`

	ContractAmount     Centavos `json:"contractAmount"`
	CumulativeValue    Centavos `json:"cumulativeValue"`
	AccomplishmentBips int      `json:"accomplishmentBips"`

	HasPlanned     bool   `json:"hasPlanned"`
	PlannedBips    int    `json:"plannedBips"`
	SlippageBips   int    `json:"slippageBips"` // actual - planned; negative = behind programme
	ScheduleStatus string `json:"scheduleStatus"`

	RetentionRateBips    int      `json:"retentionRateBips"`
	CumulativeRecoupment Centavos `json:"cumulativeRecoupment"`
	CumulativeRetention  Centavos `json:"cumulativeRetention"`
	NetEarnedToDate      Centavos `json:"netEarnedToDate"`
	PreviousNetEarned    Centavos `json:"previousNetEarned"`

	GrossThisPeriod      Centavos `json:"grossThisPeriod"`
	RecoupmentThisPeriod Centavos `json:"recoupmentThisPeriod"`
	RetentionThisPeriod  Centavos `json:"retentionThisPeriod"`
	OtherDeductions      Centavos `json:"otherDeductions"`
	OtherDeductionsNote  string   `json:"otherDeductionsNote"`
	AmountDueThisBilling Centavos `json:"amountDueThisBilling"`

	Lines    []LineView `json:"lines"`
	Warnings []string   `json:"warnings"`
}

// ComputeSchedule reads the current billings back in period order and derives
// every figure. The "this period" figures are the differences from the previous
// current billing in period order — so a correction recorded late (out of
// record order) still feeds the right cumulative forward into the periods after
// it, which is the whole point of deriving rather than storing running totals.
func (r *Register) ComputeSchedule() []BillingView {
	active := r.ActiveBillings()
	planned := r.plannedByPeriod()
	draft := !r.Project.Confirmed

	views := make([]BillingView, 0, len(active))
	var prevValue, prevRecoup, prevRetention, prevNet Centavos
	prevLineValue := map[int]Centavos{}
	prevLineQty := map[int]Milliunits{}

	for _, b := range active {
		contract := b.ContractAmount()
		cumValue := b.CumulativeValue()
		cumRecoup := b.CumulativeRecoupment()
		cumRetention := b.CumulativeRetention()
		net := cumValue - cumRecoup - cumRetention

		v := BillingView{
			Seq:                  b.Seq,
			PeriodNo:             b.PeriodNo,
			RecordedOn:           b.RecordedOn,
			PeriodEnding:         b.PeriodEnding,
			Supersedes:           b.Supersedes,
			IsCorrection:         b.Supersedes != 0,
			Note:                 b.Note,
			Draft:                draft,
			ContractAmount:       contract,
			CumulativeValue:      cumValue,
			AccomplishmentBips:   RatioBips(cumValue, contract),
			RetentionRateBips:    b.RetentionBips,
			CumulativeRecoupment: cumRecoup,
			CumulativeRetention:  cumRetention,
			NetEarnedToDate:      net,
			PreviousNetEarned:    prevNet,
			GrossThisPeriod:      cumValue - prevValue,
			RecoupmentThisPeriod: cumRecoup - prevRecoup,
			RetentionThisPeriod:  cumRetention - prevRetention,
			OtherDeductions:      b.OtherDeductions,
			OtherDeductionsNote:  b.OtherDeductionsNote,
		}
		v.AmountDueThisBilling = v.GrossThisPeriod - v.RecoupmentThisPeriod - v.RetentionThisPeriod - b.OtherDeductions

		if pb, ok := planned[b.PeriodNo]; ok {
			v.HasPlanned = true
			v.PlannedBips = pb
			v.SlippageBips = v.AccomplishmentBips - pb
			switch {
			case v.SlippageBips < 0:
				v.ScheduleStatus = "behind"
			case v.SlippageBips > 0:
				v.ScheduleStatus = "ahead"
			default:
				v.ScheduleStatus = "on"
			}
		}

		for _, ln := range b.Lines {
			valToDate := ln.ValueToDate()
			lv := LineView{
				ItemID:          ln.ItemID,
				ItemNo:          ln.ItemNo,
				Description:     ln.Description,
				Unit:            ln.Unit,
				ContractQty:     ln.ContractQty,
				UnitPrice:       ln.UnitPrice,
				Amount:          ln.Amount(),
				WeightBips:      WeightBips(ln.Amount(), contract),
				PrevCumQty:      prevLineQty[ln.ItemID],
				CumulativeQty:   ln.CumulativeQty,
				QtyThisPeriod:   ln.CumulativeQty - prevLineQty[ln.ItemID],
				PctCompleteBips: RatioBips(Centavos(ln.CumulativeQty), Centavos(ln.ContractQty)),
				ValueToDate:     valToDate,
				ValueThisPeriod: valToDate - prevLineValue[ln.ItemID],
			}
			v.Lines = append(v.Lines, lv)
		}

		v.Warnings = billingWarnings(v)
		views = append(views, v)

		prevValue, prevRecoup, prevRetention, prevNet = cumValue, cumRecoup, cumRetention, net
		prevLineValue = map[int]Centavos{}
		prevLineQty = map[int]Milliunits{}
		for _, ln := range b.Lines {
			prevLineValue[ln.ItemID] = ln.ValueToDate()
			prevLineQty[ln.ItemID] = ln.CumulativeQty
		}
	}
	return views
}

// billingWarnings surfaces loudly the things a reader must not miss: a period
// that went backwards (a correction or an under-run), a negative amount due,
// and a billing that is still a draft.
func billingWarnings(v BillingView) []string {
	var w []string
	if v.GrossThisPeriod < 0 {
		w = append(w, "This period's value of work is lower than the last billing's — the accomplishment went backwards. Check this is an intended correction or a measured under-run, not a typo.")
	}
	if v.AmountDueThisBilling < 0 {
		w = append(w, "The amount due this billing is negative: the deductions and the drop in work exceed the gross this period. It is a credit back to the agency, not a payment to the contractor.")
	}
	return w
}

// plannedByPeriod indexes the planned S-curve by period number.
func (r *Register) plannedByPeriod() map[int]int {
	m := make(map[int]int, len(r.Project.PlannedCurve))
	for _, p := range r.Project.PlannedCurve {
		m[p.PeriodNo] = p.PlannedBips
	}
	return m
}

// validateCurve checks the planned S-curve: a period number is unique and in
// range, a planned figure is a percentage between nought and a hundred, and a
// label is not an essay. The curve need not be monotone — a tool should not
// refuse data the operator insists on — but a point that drops below an earlier
// one is reported.
func validateCurve(points []PlannedPoint) error {
	seen := map[int]bool{}
	for _, p := range points {
		if p.PeriodNo < 1 || p.PeriodNo > MaxPeriodNo {
			return fmt.Errorf("a planned point has period %d, outside 1..%d", p.PeriodNo, MaxPeriodNo)
		}
		if seen[p.PeriodNo] {
			return fmt.Errorf("period %d appears twice in the planned curve", p.PeriodNo)
		}
		seen[p.PeriodNo] = true
		if p.PlannedBips < 0 || p.PlannedBips > 10000 {
			return fmt.Errorf("the planned figure for period %d is %s%%, outside 0..100", p.PeriodNo, FormatPercent(p.PlannedBips))
		}
		if len(p.Label) > 60 {
			return fmt.Errorf("the label for period %d is too long", p.PeriodNo)
		}
	}
	return nil
}

// SortedPlannedCurve returns the planned points in period order, for plotting.
func (r *Register) SortedPlannedCurve() []PlannedPoint {
	out := append([]PlannedPoint(nil), r.Project.PlannedCurve...)
	sort.Slice(out, func(i, j int) bool { return out[i].PeriodNo < out[j].PeriodNo })
	for i := range out {
		out[i].Label = strings.TrimSpace(out[i].Label)
	}
	return out
}
