package scurve

import (
	"strings"
	"testing"
)

// goldenRegister is the hand-worked scenario used across these tests and in the
// README's worked example: a 5,000,000.00-peso road contract, a 15% advance,
// 10% retention releasing at 50%.
//
//	Item      Unit  Contract Qty  Unit Price    Amount        Weight
//	B.3(1)    cu.m        2,000     350.00     700,000.00     14%
//	B.5       cu.m        1,500   1,200.00   1,800,000.00     36%
//	B.9       sq.m        1,000   2,500.00   2,500,000.00     50%
//	                                         ------------
//	                                         5,000,000.00
func goldenRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Project.AdvanceAmount = 75000000 // 750,000.00 = 15% of 5,000,000.00
	for _, it := range []BOQItem{
		{ItemNo: "B.3(1)", Description: "Earthworks", Unit: "cu.m", ContractQty: 2000000, UnitPrice: 35000},
		{ItemNo: "B.5", Description: "Aggregate subbase course", Unit: "cu.m", ContractQty: 1500000, UnitPrice: 120000},
		{ItemNo: "B.9", Description: "PCC pavement", Unit: "sq.m", ContractQty: 1000000, UnitPrice: 250000},
	} {
		if _, err := r.PutItem(it); err != nil {
			t.Fatalf("PutItem(%s): %v", it.ItemNo, err)
		}
	}
	if got := ContractAmount(r.Items); got != 500000000 {
		t.Fatalf("contract amount = %s, want 5,000,000.00", FormatMoney(got))
	}
	return r
}

func idByNo(r *Register, no string) int {
	for _, it := range r.Items {
		if it.ItemNo == no {
			return it.ID
		}
	}
	return 0
}

func TestScheduleGoldenTwoBillings(t *testing.T) {
	r := goldenRegister(t)
	// Planned curve for the slippage check.
	r.Project.PlannedCurve = []PlannedPoint{
		{PeriodNo: 1, Label: "Month 1", PlannedBips: 1500}, // 15%
		{PeriodNo: 2, Label: "Month 2", PlannedBips: 7500}, // 75%
	}

	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")

	// Billing 1: 800/2000 earthworks, 300/1500 subbase, 0 pavement.
	if _, err := r.AppendBilling(BillingInput{
		PeriodNo: 1, PeriodEnding: MustParseDate("2027-01-31"), RecordedOn: MustParseDate("2027-02-01"),
		Cumulative: map[int]Milliunits{b3: 800000, b5: 300000, b9: 0},
	}); err != nil {
		t.Fatalf("billing 1: %v", err)
	}
	// Billing 2: both earthworks and subbase complete, 400/1000 pavement.
	if _, err := r.AppendBilling(BillingInput{
		PeriodNo: 2, PeriodEnding: MustParseDate("2027-02-28"), RecordedOn: MustParseDate("2027-03-01"),
		Cumulative: map[int]Milliunits{b3: 2000000, b5: 1500000, b9: 400000},
	}); err != nil {
		t.Fatalf("billing 2: %v", err)
	}

	views := r.ComputeSchedule()
	if len(views) != 2 {
		t.Fatalf("got %d billing views, want 2", len(views))
	}

	// Billing 1, every figure against the hand calculation above.
	v1 := views[0]
	eq(t, "b1 contract", v1.ContractAmount, 500000000)
	eq(t, "b1 cumulative value", v1.CumulativeValue, 64000000) // 640,000.00
	eqi(t, "b1 accomplishment bips", v1.AccomplishmentBips, 1280)
	eq(t, "b1 recoupment", v1.CumulativeRecoupment, 9600000) // 96,000.00
	eq(t, "b1 retention", v1.CumulativeRetention, 6400000)   // 64,000.00
	eq(t, "b1 net earned", v1.NetEarnedToDate, 48000000)     // 480,000.00
	eq(t, "b1 gross this period", v1.GrossThisPeriod, 64000000)
	eq(t, "b1 amount due", v1.AmountDueThisBilling, 48000000)
	eqi(t, "b1 slippage bips", v1.SlippageBips, -220) // 12.8% - 15% = -2.2%
	if v1.ScheduleStatus != "behind" {
		t.Errorf("b1 schedule status = %q, want behind", v1.ScheduleStatus)
	}

	// Billing 2.
	v2 := views[1]
	eq(t, "b2 cumulative value", v2.CumulativeValue, 350000000) // 3,500,000.00
	eqi(t, "b2 accomplishment bips", v2.AccomplishmentBips, 7000)
	eq(t, "b2 recoupment", v2.CumulativeRecoupment, 52500000)    // 525,000.00
	eq(t, "b2 retention", v2.CumulativeRetention, 25000000)      // 250,000.00 — capped at 50%
	eq(t, "b2 net earned", v2.NetEarnedToDate, 272500000)        // 2,725,000.00
	eq(t, "b2 previous net", v2.PreviousNetEarned, 48000000)     // 480,000.00
	eq(t, "b2 gross this period", v2.GrossThisPeriod, 286000000) // 2,860,000.00
	eq(t, "b2 recoup this period", v2.RecoupmentThisPeriod, 42900000)
	eq(t, "b2 retention this period", v2.RetentionThisPeriod, 18600000)
	eq(t, "b2 amount due", v2.AmountDueThisBilling, 224500000) // 2,245,000.00
	eqi(t, "b2 slippage bips", v2.SlippageBips, -500)
}

func TestRetentionReleasesAtHalfByDefaultButHeldWhenToldTo(t *testing.T) {
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	cum := map[int]Milliunits{b3: 2000000, b5: 1500000, b9: 400000} // 70% complete, 3,500,000.00

	// Default: no further retention beyond the 50% point (2,500,000.00) -> 10%
	// of 2,500,000.00 = 250,000.00.
	if _, err := r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: cum}); err != nil {
		t.Fatal(err)
	}
	eq(t, "retention capped at half", r.ComputeSchedule()[0].CumulativeRetention, 25000000)

	// Not on schedule: retention held on the whole value -> 10% of 3,500,000.00
	// = 350,000.00.
	r2 := goldenRegister(t)
	if _, err := r2.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: cum, ContinueRetentionBeyond50: true}); err != nil {
		t.Fatal(err)
	}
	eq(t, "retention on whole value", r2.ComputeSchedule()[0].CumulativeRetention, 35000000)
}

func TestRecoupmentNeverExceedsTheAdvanceAndFullyRecoupsAt100(t *testing.T) {
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	if _, err := r.AppendBilling(BillingInput{
		PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 2000000, b5: 1500000, b9: 1000000}, // 100%
	}); err != nil {
		t.Fatal(err)
	}
	v := r.ComputeSchedule()[0]
	eqi(t, "accomplishment at 100%", v.AccomplishmentBips, 10000)
	eq(t, "advance fully recouped", v.CumulativeRecoupment, r.Project.AdvanceAmount)
}

func TestOverRunIsRefusedNotSilentlyBilled(t *testing.T) {
	r := goldenRegister(t)
	b3 := idByNo(r, "B.3(1)")
	_, err := r.AppendBilling(BillingInput{
		PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 2500000}, // 2,500 > 2,000 contract
	})
	if err == nil {
		t.Fatal("an over-run above the contract quantity was accepted")
	}
	if !strings.Contains(err.Error(), "variation order") {
		t.Fatalf("error = %q, want it to point at a variation order", err)
	}
}

func TestANegativePeriodIsShownNotHidden(t *testing.T) {
	// Period 2 measures less work than period 1 (a correction after an
	// over-measurement). The gross this period and the amount due go negative,
	// and both are surfaced with a warning rather than floored to zero.
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	if _, err := r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 1500000, b5: 1000000, b9: 0}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AppendBilling(BillingInput{PeriodNo: 2, Cumulative: map[int]Milliunits{b3: 1000000, b5: 800000, b9: 0}}); err != nil {
		t.Fatal(err)
	}
	v2 := r.ComputeSchedule()[1]
	if v2.GrossThisPeriod >= 0 {
		t.Fatalf("gross this period = %s, want a negative figure", FormatMoney(v2.GrossThisPeriod))
	}
	if v2.AmountDueThisBilling >= 0 {
		t.Fatalf("amount due = %s, want negative (a credit back)", FormatMoney(v2.AmountDueThisBilling))
	}
	if len(v2.Warnings) == 0 {
		t.Fatal("a backwards period must warn")
	}
}

func TestCorrectionRecordedLateStillFeedsForward(t *testing.T) {
	// Trap 16 / replay order: record P1 and P2, then correct P1 after P2 already
	// exists. Because the schedule is derived in period order, P2's this-period
	// gross must be measured against the CORRECTED P1, not the original.
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")

	b1, _ := r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 800000, b5: 300000, b9: 0}})
	r.AppendBilling(BillingInput{PeriodNo: 2, Cumulative: map[int]Milliunits{b3: 2000000, b5: 1500000, b9: 400000}})

	// Correct P1 upward to 1,000,000 earthworks (was 800,000), recorded last.
	if _, err := r.AppendBilling(BillingInput{
		PeriodNo: 1, Supersedes: b1.Seq,
		Cumulative: map[int]Milliunits{b3: 1000000, b5: 300000, b9: 0},
	}); err != nil {
		t.Fatalf("correction: %v", err)
	}

	views := r.ComputeSchedule()
	if len(views) != 2 {
		t.Fatalf("got %d active views, want 2 (the superseded P1 is not counted)", len(views))
	}
	// Corrected P1 cumulative: 1,000,000x350 + 300,000x1200 = 350,000 + 360,000 = 710,000.00
	eq(t, "corrected P1 cumulative", views[0].CumulativeValue, 71000000)
	// P2 cumulative is unchanged at 3,500,000.00; its gross this period is now
	// measured against the corrected 710,000.00: 3,500,000 - 710,000 = 2,790,000.00
	eq(t, "P2 cumulative", views[1].CumulativeValue, 350000000)
	eq(t, "P2 gross against corrected P1", views[1].GrossThisPeriod, 279000000)
}

func TestSecondBillingForAPeriodNeedsASupersede(t *testing.T) {
	r := goldenRegister(t)
	b3 := idByNo(r, "B.3(1)")
	if _, err := r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 800000}}); err != nil {
		t.Fatal(err)
	}
	_, err := r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 900000}})
	if err == nil {
		t.Fatal("a second billing for period 1 without a supersede was accepted")
	}
	if !strings.Contains(err.Error(), "supersede") {
		t.Fatalf("error = %q, want it to require a supersede", err)
	}
}

func TestABillingIsFrozenAgainstLaterBOQEdits(t *testing.T) {
	// Trap 15: a recorded billing keeps its own snapshot of the unit prices, so
	// editing the live bill of quantities afterwards cannot rewrite a figure
	// already claimed.
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 800000, b5: 300000, b9: 0}})
	before := r.ComputeSchedule()[0].CumulativeValue

	// Double the earthworks unit price on the live BOQ.
	it, _ := r.FindItem(b3)
	it.UnitPrice = 70000
	if _, err := r.PutItem(it); err != nil {
		t.Fatal(err)
	}
	after := r.ComputeSchedule()[0].CumulativeValue
	if before != after {
		t.Fatalf("the recorded billing changed from %s to %s when the live BOQ was edited",
			FormatMoney(before), FormatMoney(after))
	}
	if r.BillingsUsing(b3) != 1 {
		t.Fatalf("BillingsUsing(b3) = %d, want 1 — the operator must be warned the old figure is frozen", r.BillingsUsing(b3))
	}
}

func TestAccomplishmentComesFromValuesNotSummedRoundedWeights(t *testing.T) {
	// Ways-to-mislead #1: three equal items whose rounded weights sum to 99.99%,
	// not 100%. At full completion the weighted accomplishment must still be
	// exactly 100%, because it is value/contract in centavos, never the sum of
	// the rounded display weights.
	r := New()
	for _, no := range []string{"X1", "X2", "X3"} {
		r.PutItem(BOQItem{ItemNo: no, Description: "third", Unit: "lot", ContractQty: 1000, UnitPrice: 33333333})
	}
	contract := ContractAmount(r.Items)
	var weightSum int
	for _, it := range r.Items {
		weightSum += WeightBips(it.Amount(), contract)
	}
	if weightSum == 10000 {
		t.Fatalf("the rounded weights happen to sum to exactly 100%%; pick figures where they do not to make this test meaningful")
	}
	ids := []int{r.Items[0].ID, r.Items[1].ID, r.Items[2].ID}
	r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{ids[0]: 1000, ids[1]: 1000, ids[2]: 1000}})
	v := r.ComputeSchedule()[0]
	if v.AccomplishmentBips != 10000 {
		t.Fatalf("accomplishment at full completion = %s%%, want exactly 100%% (summed weights were %s%%)",
			FormatPercent(v.AccomplishmentBips), FormatPercent(weightSum))
	}
}

// eq / eqi are terse assertion helpers for centavos and bips.
func eq(t *testing.T, name string, got, want Centavos) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %s, want %s", name, FormatMoney(got), FormatMoney(want))
	}
}
func eqi(t *testing.T, name string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", name, got, want)
	}
}
