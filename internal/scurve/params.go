package scurve

// Every rate and threshold this tool applies lives here, is held on the project
// as an editable figure, and is stamped in the interface with the instrument it
// comes from and the date that was checked. Nothing here is invented: the
// figures are those confirmed in the Open MSME law check against the
// Implementing Rules and Regulations of the New Government Procurement Act
// (Republic Act No. 12009), verified 22 December 2026.
//
// They are still only defaults. A specific agency contract, or a private
// progress-billing contract, sets its own advance, its own retention and its
// own release point, and the tool's arithmetic follows the project's figure
// once it is set. Where a figure is genuinely unsettled it is shipped as a
// parameter the operator must fill, never as a guess — see WarrantySecurity.

// Figures expressed in basis points: 100 bips = 1 per cent, 10000 bips = 100
// per cent. Rates are integers so ten per cent is exactly ten per cent.
const (
	// AdvancePaymentCeilingBips is the 15% ceiling on the advance (down)
	// payment under the IRR of RA 12009. It is a ceiling, not the amount taken:
	// the project records the advance actually received.
	AdvancePaymentCeilingBips = 1500

	// RetentionBips is the 10% retention withheld from the amount due before
	// the other deductions, under the IRR of RA 12009.
	RetentionBips = 1000

	// RetentionReleaseAtBips is the 50%-of-contract point at and beyond which
	// retention need not be withheld on further work, if the work is on
	// schedule and satisfactory — a judgement the operator makes, not the
	// tool. Expressed as a fraction of the contract amount.
	RetentionReleaseAtBips = 5000

	// LiquidatedDamagesPerDayBips is the floor on liquidated/delay damages: at
	// least 0.1% per day of the cost of the unperformed part. The tool does not
	// compute delay damages into a billing (the unperformed cost and the
	// approved time extension are the engineer's to determine); this constant
	// backs the figure quoted in the interface and README only.
	LiquidatedDamagesPerDayBips = 10
)

const (
	// RA12009StartISO is the date from which a government project advertised on
	// or after it is governed by RA 12009 rather than the old RA 9184.
	RA12009StartISO = "2025-02-25"
)

// GoverningLaw names the procurement law that applies to a government project,
// chosen from the date the project was advertised.
type GoverningLaw string

const (
	LawRA12009 GoverningLaw = "RA 12009" // advertised on or after 25 Feb 2025
	LawRA9184  GoverningLaw = "RA 9184"  // advertised earlier
	LawPrivate GoverningLaw = "Private"  // not a government project
)

// GoverningLawFor picks the law from the advertisement date of a government
// project. A government project with no advertisement date recorded cannot be
// placed under either law with confidence, so the caller is told it is unknown
// and the interface asks for the date rather than guessing.
func GoverningLawFor(advertised Date, government bool) (GoverningLaw, bool) {
	if !government {
		return LawPrivate, true
	}
	if advertised.Zero() {
		return "", false
	}
	start := MustParseDate(RA12009StartISO)
	if advertised.Before(start) {
		return LawRA9184, true
	}
	return LawRA12009, true
}

// RuleSource records where a shipped figure comes from, for the README table
// and for the interface so an operator sees the basis without reading the code.
type RuleSource struct {
	Rule          string `json:"rule"`
	Figure        string `json:"figure"`
	URL           string `json:"url"`
	EffectiveDate string `json:"effectiveDate"`
	Verified      string `json:"verified"`
	Settled       bool   `json:"settled"`
}

// Sources is the provenance of every default figure, verified 22 December 2026
// in the Open MSME law check against the IRR of RA 12009.
func Sources() []RuleSource {
	const irr = "https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf"
	return []RuleSource{
		{
			Rule:          "Governing law: New Government Procurement Act (RA 12009) replacing RA 9184",
			Figure:        "A government project advertised on or after 25 February 2025 follows RA 12009; earlier projects follow RA 9184. Private contracts follow the contract.",
			URL:           irr,
			EffectiveDate: "2025-02-25",
			Verified:      "2026-12-22",
			Settled:       true,
		},
		{
			Rule:          "Advance payment ceiling",
			Figure:        "At most 15% of the contract price, against a letter of credit, bank guarantee or surety bond.",
			URL:           irr,
			EffectiveDate: "2025-02-25",
			Verified:      "2026-12-22",
			Settled:       true,
		},
		{
			Rule:          "Retention",
			Figure:        "10% of the amount due before the other deductions, until work is 50% complete; thereafter none if on schedule and satisfactory, otherwise 10%.",
			URL:           irr,
			EffectiveDate: "2025-02-25",
			Verified:      "2026-12-22",
			Settled:       true,
		},
		{
			Rule:          "Liquidated / delay damages (not computed by this tool)",
			Figure:        "At least 0.1% of the cost of the unperformed part per day; at 10% of the contract price the contract may be rescinded.",
			URL:           irr,
			EffectiveDate: "2025-02-25",
			Verified:      "2026-12-22",
			Settled:       true,
		},
		{
			Rule:          "Warranty security rate; detailed treatment of negative slippage",
			Figure:        "Not settled in the law check. Shipped as a figure the operator must set, never guessed.",
			URL:           irr,
			EffectiveDate: "",
			Verified:      "2026-12-22",
			Settled:       false,
		},
	}
}

// Sanity caps so a mistyped figure cannot wreck a register.
const (
	MaxBips      = 10000 // 100 per cent
	MaxItems     = 2000
	MaxBillings  = 2000
	MaxTextLen   = 500
	MaxUnitLen   = 24
	MaxItemNoLen = 40
	MaxPeriodNo  = 600
)
