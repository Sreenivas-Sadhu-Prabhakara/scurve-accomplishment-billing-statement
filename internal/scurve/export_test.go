package scurve

import (
	"strings"
	"testing"
)

func firstView(t *testing.T) (*Register, BillingView) {
	t.Helper()
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	if _, err := r.AppendBilling(BillingInput{PeriodNo: 1, PeriodEnding: MustParseDate("2027-01-31"),
		Cumulative: map[int]Milliunits{b3: 800000, b5: 300000, b9: 0}}); err != nil {
		t.Fatal(err)
	}
	return r, r.ComputeSchedule()[0]
}

func TestSWAExportIsStampedAsTheToolsOwnLayoutAndDraft(t *testing.T) {
	r, v := firstView(t)
	var sb strings.Builder
	if err := WriteSWACSV(&sb, r.Project, v); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, must := range []string{
		"OWN WORKING LAYOUT", // the honesty stamp (trap 2)
		"DRAFT",              // not confirmed yet (trap 3)
		"B.3(1)",             // a line is present
		"640,000.00",         // cumulative value appears
	} {
		if !strings.Contains(out, must) {
			t.Errorf("SWA export missing %q\n%s", must, out)
		}
	}
}

func TestCoverExportShowsTheDeductionChainAndFlipsStampWhenConfirmed(t *testing.T) {
	r, v := firstView(t)
	var sb strings.Builder
	if err := WriteCoverCSV(&sb, r.Project, v); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, must := range []string{
		"Value of work accomplished to date",
		"advance payment recouped",
		"retention to date",
		"AMOUNT DUE THIS BILLING",
		"480,000.00", // the amount due from the hand calc
		"DRAFT",
	} {
		if !strings.Contains(out, must) {
			t.Errorf("cover export missing %q\n%s", must, out)
		}
	}

	// Confirm the figures: the DRAFT stamp must go.
	r.Project.Confirmed = true
	v2 := r.ComputeSchedule()[0]
	sb.Reset()
	if err := WriteCoverCSV(&sb, r.Project, v2); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sb.String(), "DRAFT") {
		t.Error("the cover is still stamped DRAFT after the figures were confirmed")
	}
	if !strings.Contains(sb.String(), "Still not the prescribed form") {
		t.Error("a confirmed export must still disclaim that it is not the prescribed form")
	}
}

func TestExportRetentionRateMatchesTheSnapshot(t *testing.T) {
	// The cover prints the retention rate from the billing's own snapshot, not a
	// figure reconstructed by dividing, so a release-at-50% billing still shows
	// 10% rather than an implied lower rate.
	r := goldenRegister(t)
	b3, b5, b9 := idByNo(r, "B.3(1)"), idByNo(r, "B.5"), idByNo(r, "B.9")
	r.AppendBilling(BillingInput{PeriodNo: 1, Cumulative: map[int]Milliunits{b3: 2000000, b5: 1500000, b9: 400000}})
	v := r.ComputeSchedule()[0]
	var sb strings.Builder
	WriteCoverCSV(&sb, r.Project, v)
	if !strings.Contains(sb.String(), "retention to date (10%)") {
		t.Errorf("cover should show the 10%% snapshot rate\n%s", sb.String())
	}
}
