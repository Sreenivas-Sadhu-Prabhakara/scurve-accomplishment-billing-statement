package scurve

import (
	"encoding/csv"
	"fmt"
	"io"
)

// The Statement of Work Accomplished and the progress-billing cover are laid
// out here, in this one file, and nowhere else. The layout is THIS TOOL'S OWN
// working layout. It is NOT the prescribed DPWH or agency form, and it is not a
// COA format. Every export says so on its face, because a tool that dresses an
// invented column order up as the published form is how a wrong return gets
// filed. Check the columns against the current prescribed form before you file
// anything built from this.
//
// Keeping both exports in one file is deliberate: there is exactly one place to
// change if the prescribed layout is sourced and adopted later.

const layoutNotice = "THIS IS THIS TOOL'S OWN WORKING LAYOUT, NOT THE PRESCRIBED DPWH/agency/COA FORM — check every column against the current prescribed form before filing."

// draftStamp returns the status line that heads every export.
func draftStamp(draft bool) string {
	if draft {
		return "DRAFT — figures NOT confirmed. Confirm the contract figures in the tool before filing."
	}
	return "Figures confirmed by the operator. Still not the prescribed form — see the notice below."
}

func pesos(c Centavos, currency string) string {
	if currency == "" {
		currency = "PHP"
	}
	return currency + " " + FormatMoney(c)
}

// WriteSWACSV writes the Statement of Work Accomplished for one billing: the
// line-by-line work done, in this tool's own column order.
func WriteSWACSV(out io.Writer, p Project, v BillingView) error {
	w := csv.NewWriter(out)
	rows := [][]string{
		{"Statement of Work Accomplished (Open MSME, SCurve) — working layout"},
		{draftStamp(v.Draft)},
		{layoutNotice},
		{},
		{"Project", p.Name},
		{"Contract ID", p.ContractID},
		{"Contractor", p.Contractor},
		{"Implementing agency / owner", p.Agency},
		{"Progress billing no.", fmt.Sprintf("%d", v.PeriodNo)},
		{"Period ending", v.PeriodEnding.String()},
		{"Recorded on", v.RecordedOn.String()},
		{"Currency", p.Currency},
		{},
		{"Item No", "Description", "Unit", "Contract Qty", "Unit Price", "Contract Amount",
			"Weight %", "Qty to date", "% complete", "Value to date", "Value this period"},
	}
	for _, ln := range v.Lines {
		rows = append(rows, []string{
			ln.ItemNo, ln.Description, ln.Unit,
			FormatQty(ln.ContractQty), FormatMoney(ln.UnitPrice), FormatMoney(ln.Amount),
			FormatPercent(ln.WeightBips), FormatQty(ln.CumulativeQty), FormatPercent(ln.PctCompleteBips),
			FormatMoney(ln.ValueToDate), FormatMoney(ln.ValueThisPeriod),
		})
	}
	rows = append(rows,
		[]string{"TOTAL", "", "", "", "", FormatMoney(v.ContractAmount), "100",
			"", FormatPercent(v.AccomplishmentBips), FormatMoney(v.CumulativeValue), FormatMoney(v.GrossThisPeriod)},
		[]string{},
		[]string{"Weighted accomplishment to date", FormatPercent(v.AccomplishmentBips) + "%"},
	)
	if v.HasPlanned {
		rows = append(rows,
			[]string{"Planned to date", FormatPercent(v.PlannedBips) + "%"},
			[]string{"Slippage (actual - planned)", slippageText(v)},
		)
	}
	for _, msg := range v.Warnings {
		rows = append(rows, []string{"WARNING", msg})
	}
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

// WriteCoverCSV writes the progress-billing cover for one billing: the money
// summary from the value of work done to the amount due this billing.
func WriteCoverCSV(out io.Writer, p Project, v BillingView) error {
	w := csv.NewWriter(out)
	cur := p.Currency
	rows := [][]string{
		{"Progress-billing cover (Open MSME, SCurve) — working layout"},
		{draftStamp(v.Draft)},
		{layoutNotice},
		{},
		{"Project", p.Name},
		{"Contract ID", p.ContractID},
		{"Contractor", p.Contractor},
		{"Progress billing no.", fmt.Sprintf("%d", v.PeriodNo)},
		{"Period ending", v.PeriodEnding.String()},
		{"Contract amount", pesos(v.ContractAmount, cur)},
		{"Weighted accomplishment to date", FormatPercent(v.AccomplishmentBips) + "%"},
		{},
		{"Line", "Amount"},
		{"Value of work accomplished to date", pesos(v.CumulativeValue, cur)},
		{"Less: advance payment recouped to date", pesos(v.CumulativeRecoupment, cur)},
		{fmt.Sprintf("Less: retention to date (%s%%)", FormatPercent(v.RetentionRateBips)), pesos(v.CumulativeRetention, cur)},
		{"Net amount earned to date", pesos(v.NetEarnedToDate, cur)},
		{"Less: net amount earned in previous billings", pesos(v.PreviousNetEarned, cur)},
		{"Net earned this period", pesos(v.NetEarnedToDate-v.PreviousNetEarned, cur)},
	}
	if v.OtherDeductions != 0 || v.OtherDeductionsNote != "" {
		label := "Less: other deductions this period"
		if v.OtherDeductionsNote != "" {
			label += " (" + v.OtherDeductionsNote + ")"
		}
		rows = append(rows, []string{label, pesos(v.OtherDeductions, cur)})
	}
	rows = append(rows,
		[]string{"AMOUNT DUE THIS BILLING", pesos(v.AmountDueThisBilling, cur)},
		[]string{},
		[]string{"This period: gross value", pesos(v.GrossThisPeriod, cur)},
		[]string{"This period: advance recouped", pesos(v.RecoupmentThisPeriod, cur)},
		[]string{"This period: retention withheld", pesos(v.RetentionThisPeriod, cur)},
	)
	for _, msg := range v.Warnings {
		rows = append(rows, []string{"WARNING", msg})
	}
	if err := w.WriteAll(rows); err != nil {
		return err
	}
	w.Flush()
	return w.Error()
}

func slippageText(v BillingView) string {
	s := FormatPercent(v.SlippageBips) + "%"
	switch v.ScheduleStatus {
	case "behind":
		return s + " (behind programme)"
	case "ahead":
		return s + " (ahead of programme)"
	default:
		return s + " (on programme)"
	}
}
