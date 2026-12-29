# SCurve — Accomplishment Billing & Statement of Work Accomplished

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, free and open-source tools for micro and small businesses.

A single-binary tool for Philippine contractors that builds a progress billing
the way the engineer wants it: load the bill of quantities, enter the cumulative
quantity of each item done, and the tool works out the weighted percentage of
accomplishment, the value of work to date, the advance recouped and the
retention withheld, the amount due this billing, and the planned-versus-actual
S-curve. It runs on your own machine and sends nothing anywhere.

## What it does

- Holds the **bill of quantities** — item number, unit, contract quantity, unit
  price — and derives each line's amount and cost weight, and the contract
  amount.
- For each progress billing, takes the **cumulative quantity** of each item done
  and computes the **weighted accomplishment** (peso value of work ÷ contract
  amount, in integer centavos — never the sum of rounded item weights).
- Computes the **deduction chain**: advance recoupment proportional to the work
  done (capped at the advance), retention at the set rate to the release point,
  and the **amount due this billing** net of the previous billings.
- Plots the **planned-versus-actual S-curve** and reports the **slippage** per
  period (actual − planned; negative is behind programme).
- Exports the **Statement of Work Accomplished** and the **progress-billing
  cover** as CSV, and prints both.

Billings are **append-only**: a correction is a new billing that supersedes the
old one, and every total is derived by reading the billings back. Each billing
keeps its own snapshot of the unit prices and rates it used, so editing the live
bill of quantities later never rewrites a figure already claimed.

## Who it's for

Philippine contractors billing progress on **DPWH** and private progress-billing
projects — the small and medium outfits where the person building the billing is
also running the site. One register is one contract.

## The named rules it implements

The default figures are those confirmed in the Open MSME law check against the
IRR of RA 12009, **verified 22 December 2026**. They are defaults the specific
contract overrides; the arithmetic follows your figure once you save it.

| Rule | Figure (default) | Effective | Source | Verified |
|------|------------------|-----------|--------|----------|
| New Government Procurement Act (RA 12009) replaces RA 9184 | Government project advertised on/after 25 Feb 2025 → RA 12009; earlier → RA 9184; private → the contract | 2025-02-25 | [IRR of RA 12009, Annex A](https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf) | 2026-12-22 |
| Advance payment ceiling | ≤ 15% of the contract price, against a security | 2025-02-25 | [IRR of RA 12009, Annex A](https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf) | 2026-12-22 |
| Retention | 10% of the amount due before deductions, until 50% complete; then released if on schedule and satisfactory | 2025-02-25 | [IRR of RA 12009, Annex A](https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf) | 2026-12-22 |
| Liquidated / delay damages (**not computed by this tool**) | ≥ 0.1% of the cost of the unperformed part per day; rescission possible at 10% of contract | 2025-02-25 | [IRR of RA 12009, Annex A](https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf) | 2026-12-22 |
| Warranty security rate; detailed treatment of negative slippage | **Unsettled — shipped unset; you enter your own** | — | [IRR of RA 12009, Annex A](https://dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Annex-A.pdf) | 2026-12-22 |

Also carried, from the law check, for reference (not part of the billing
arithmetic): the Resolution adopting the IRR —
<https://www.dbm.gov.ph/wp-content/uploads/Issuances/2025/GPPB-Resolution/IRR-RA-12009-Resolution-No-02-2025.pdf>.

The tool does **not** implement BIR e-invoicing or the creditable-withholding-tax
invoice line: the e-invoicing mandate is not in force until 1 May 2027 and a
progress-billing cover is not a BIR invoice. Any withholding the agency applies
is entered by you as an "other deduction".

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o scurve-accomplishment-billing-statement .
./scurve-accomplishment-billing-statement
# or: go run .
# a different port or data file:
./scurve-accomplishment-billing-statement -addr 127.0.0.1:8137 -data ~/my-contract.json
# the tests:
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to loopback, so it is not reachable
from your network unless you change `-addr`.

## Scope and accuracy — what it does **not** do

- It is a **planning and documentation aid**, not legal, accounting or
  engineering advice. It files nothing and is connected to no agency system.
- The **Statement of Work Accomplished and the cover are this tool's own working
  layout**, not the prescribed DPWH, agency or COA form. Every export says so and
  is stamped **DRAFT** until you confirm the contract figures in the tool. Check
  every column against the current prescribed form before filing.
- It **issues no variation order**: a cumulative quantity above the contract
  quantity is refused, not billed. Raise the contract quantity (a variation) on
  the bill of quantities first.
- It does **not** compute liquidated damages, VAT or withholding tax. Those are
  the engineer's and the BIR's to determine; enter any such deduction yourself.
- It knows only what you type in: a quantity typed wrongly stays wrong, and an
  item you did not add cannot appear.
- All money is held and computed in **integer centavos**; all rates in integer
  basis points. Rounding is half away from zero, applied once. No binary floats
  touch a peso figure.
- Everything stays **on your machine**: no outbound network call of any kind, no
  account, no telemetry. The data file is readable by its owner and nobody else.

## Licence

MIT. See [LICENSE](LICENSE).
