package scurve

import (
	"strings"
	"testing"
)

func TestGoverningLawFromAdvertisementDate(t *testing.T) {
	cases := []struct {
		name       string
		advertised string
		government bool
		wantLaw    GoverningLaw
		wantKnown  bool
	}{
		{"on the changeover date is the new act", "2025-02-25", true, LawRA12009, true},
		{"after the changeover is the new act", "2026-06-01", true, LawRA12009, true},
		{"before the changeover is the old act", "2025-02-24", true, LawRA9184, true},
		{"well before is the old act", "2020-01-01", true, LawRA9184, true},
		{"a private contract follows the contract", "2026-06-01", false, LawPrivate, true},
		{"a government project with no date cannot be placed", "", true, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			law, known := GoverningLawFor(MustParseDate(c.advertised), c.government)
			if known != c.wantKnown {
				t.Fatalf("known = %v, want %v", known, c.wantKnown)
			}
			if known && law != c.wantLaw {
				t.Fatalf("law = %q, want %q", law, c.wantLaw)
			}
		})
	}
}

func TestParsePercentBips(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"10", 1000}, {"10.5", 1050}, {"2.25", 225}, {"0", 0}, {"15", 1500}, {"100", 10000},
	}
	for _, c := range cases {
		got, err := ParsePercentBips(c.in)
		if err != nil {
			t.Errorf("ParsePercentBips(%q): %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParsePercentBips(%q) = %d bips, want %d", c.in, got, c.want)
		}
	}
	for _, bad := range []string{"101", "-5", "10.555"} {
		if _, err := ParsePercentBips(bad); err == nil {
			t.Errorf("ParsePercentBips(%q) was accepted", bad)
		}
	}
	// FormatPercent round-trips through ParsePercentBips.
	for _, b := range []int{0, 1000, 1050, 225, 10000} {
		if got, err := ParsePercentBips(FormatPercent(b)); err != nil || got != b {
			t.Errorf("round-trip %d -> %q -> %d (err %v)", b, FormatPercent(b), got, err)
		}
	}
}

func TestSaveProjectValidates(t *testing.T) {
	r := New()
	if err := r.SaveProject(Project{Name: "Road", RetentionBips: 1000, RetentionReleaseAtBips: 5000, Currency: "PHP"}); err != nil {
		t.Fatalf("a good project was refused: %v", err)
	}
	// A rate typed as a percentage number (25) rather than bips is out of range
	// only if it exceeds 100%. 10001 bips (over 100%) must be refused.
	if err := r.SaveProject(Project{RetentionBips: 10001}); err == nil {
		t.Error("a retention over 100% was accepted")
	}
	if err := r.SaveProject(Project{RetentionBips: -1}); err == nil {
		t.Error("a negative retention was accepted")
	}
	if err := r.SaveProject(Project{AdvanceAmount: -1}); err == nil {
		t.Error("a negative advance was accepted")
	}
	// A duplicate period in the planned curve is refused.
	if err := r.SaveProject(Project{PlannedCurve: []PlannedPoint{{PeriodNo: 1, PlannedBips: 1000}, {PeriodNo: 1, PlannedBips: 2000}}}); err == nil {
		t.Error("a duplicate planned period was accepted")
	}
}

func TestWarrantyRateIsAnUnsettledParameterNotAGuess(t *testing.T) {
	// The law check could not settle the warranty security rate, so the tool
	// ships it as zero (unset) and the Sources table marks it unsettled. It is
	// never seeded with an invented figure.
	r := New()
	if r.Project.WarrantyBips != 0 {
		t.Fatalf("warranty rate ships as %d bips; it must ship unset (0) because it is unsettled", r.Project.WarrantyBips)
	}
	var found bool
	for _, s := range Sources() {
		if strings.Contains(s.Rule, "Warranty") {
			found = true
			if s.Settled {
				t.Error("the warranty source is marked settled; the law check could not settle it")
			}
		}
	}
	if !found {
		t.Error("the Sources table does not mention the warranty rate")
	}
}

func TestNormaliseRepairsCountersAndNils(t *testing.T) {
	r := &Register{Items: []BOQItem{{ID: 7, ItemNo: "A", Description: "d", Unit: "lot", ContractQty: 1000, UnitPrice: 100}}}
	r.Normalise()
	if r.NextItemID <= 7 {
		t.Errorf("NextItemID = %d, want > 7", r.NextItemID)
	}
	if r.Billings == nil || r.Project.PlannedCurve == nil {
		t.Error("Normalise left a nil slice that the rest of the code assumes is non-nil")
	}
	if r.Project.Currency != "PHP" {
		t.Errorf("currency = %q, want the PHP default filled in", r.Project.Currency)
	}
}
