package scurve

import (
	"fmt"
	"math/big"
	"strings"
)

// Money and quantities in this tool are integers, never binary floats. A
// progress billing on a government contract is reconciled to the centavo by the
// agency and by the Commission on Audit, and 0.1 + 0.2 is not 0.3 in a float64.
//
//   - Centavos is an amount of Philippine pesos in its minor unit (1 peso = 100
//     centavos). It can be negative: a corrected billing can turn a period into
//     a net deduction, and hiding that behind a floor of zero would be a lie.
//   - Milliunits is a work quantity to three decimal places (a cubic metre, a
//     kilogram, a linear metre). Three places is enough for any unit a bill of
//     quantities uses and keeps the integer small.
//
// The value of a quantity of work — quantity times unit price — is the one
// multiplication that leaves the integer grid, and it is done in math/big so a
// large contract (billions of centavos) cannot overflow, then rounded back to a
// whole centavo. Rounding is half away from zero, applied once, and tested.
type Centavos int64

// Milliunits is a quantity to three decimal places.
type Milliunits int64

const (
	centavosPerPeso = 100
	milliPerUnit    = 1000
	moneyDecimals   = 2
	qtyDecimals     = 3
	// maxIntegerDigits caps the whole-number part of any typed figure. A
	// fifteen-digit peso amount is already a trillion pesos; the cap is there
	// so a pasted essay cannot become a number.
	maxIntegerDigits = 15
)

// ParseMoney reads a peso amount a person typed and returns centavos. It
// accepts an optional thousands grouping — international (1,234,567) or Indian
// (12,34,567) — and a single decimal point with up to two places. It refuses a
// decimal comma and a malformed group, because "1,5" and "80,50" and "1,00,00"
// have each been silently mangled into the wrong number by a tool that stripped
// every comma. A bare "." or an empty string is not an amount.
//
// It does not accept a sign: an amount a person enters (a unit price, an
// advance, an assessed figure) is not negative. Figures the tool computes can
// be negative, and those are formatted by FormatMoney, never parsed back from a
// person.
func ParseMoney(raw string) (Centavos, error) {
	n, err := parseFixed(raw, moneyDecimals)
	if err != nil {
		return 0, err
	}
	return Centavos(n), nil
}

// ParseQty reads a work quantity and returns milliunits, with the same grouping
// rules as ParseMoney but up to three decimal places. A quantity is never
// negative.
func ParseQty(raw string) (Milliunits, error) {
	n, err := parseFixed(raw, qtyDecimals)
	if err != nil {
		return 0, err
	}
	return Milliunits(n), nil
}

// parseFixed does the shared work: validate the grouping, split off the
// fraction, and assemble a scaled integer. decimals is the number of places the
// scaled integer carries (2 for money, 3 for a quantity).
func parseFixed(raw string, decimals int) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("that is blank, not a number")
	}
	// Only digits, commas and at most one dot are allowed. A sign, a space, a
	// currency symbol or a letter is refused with the text as typed, so the
	// person can see what the tool saw.
	for _, r := range s {
		if (r < '0' || r > '9') && r != ',' && r != '.' {
			return 0, fmt.Errorf("%q is not a number: use digits, an optional comma grouping and a single decimal point", raw)
		}
	}

	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if strings.Contains(fracPart, ".") {
		return 0, fmt.Errorf("%q has more than one decimal point", raw)
	}
	if hasDot && fracPart == "" && intPart == "" {
		return 0, fmt.Errorf("%q is not a number", raw)
	}

	digits, err := ungroup(intPart, raw)
	if err != nil {
		return 0, err
	}
	if len(digits) > maxIntegerDigits {
		return 0, fmt.Errorf("%q is too large for this tool", raw)
	}

	if len(fracPart) > decimals {
		return 0, fmt.Errorf("%q has more than %d decimal places", raw, decimals)
	}
	// Pad the fraction out to the full scale: "5" at two places is 50 centavos.
	frac := fracPart + strings.Repeat("0", decimals-len(fracPart))

	combined := digits + frac
	if combined == "" {
		return 0, fmt.Errorf("%q is not a number", raw)
	}
	var value int64
	for _, r := range combined {
		value = value*10 + int64(r-'0')
	}
	return value, nil
}

// ungroup validates the thousands grouping of an integer part and returns its
// bare digits. A grouped number must have a rightmost group of exactly three
// digits, a leftmost group of one to three, and every group in between the same
// length — three throughout for the international style, two throughout for the
// Indian style. Anything else (a stray two-digit tail, a lone "1,5") is an
// error rather than a guess.
func ungroup(intPart, raw string) (string, error) {
	if intPart == "" {
		return "", nil // a number like ".5"
	}
	if !strings.Contains(intPart, ",") {
		if !allDigits(intPart) {
			return "", fmt.Errorf("%q is not a number", raw)
		}
		return intPart, nil
	}
	groups := strings.Split(intPart, ",")
	for _, g := range groups {
		if g == "" || !allDigits(g) {
			return "", fmt.Errorf("%q has a misplaced comma", raw)
		}
	}
	last := groups[len(groups)-1]
	if len(last) != 3 {
		return "", fmt.Errorf("%q has a misplaced comma: a grouped number ends in a group of three digits", raw)
	}
	first := groups[0]
	if len(first) < 1 || len(first) > 3 {
		return "", fmt.Errorf("%q has a misplaced comma", raw)
	}
	middle := groups[1 : len(groups)-1]
	if len(middle) > 0 {
		want := len(middle[0])
		if want != 2 && want != 3 {
			return "", fmt.Errorf("%q has a misplaced comma", raw)
		}
		for _, g := range middle {
			if len(g) != want {
				return "", fmt.Errorf("%q mixes grouping styles", raw)
			}
		}
	}
	return strings.Join(groups, ""), nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return len(s) > 0
}

// ParsePercentBips reads a rate a person typed as a percentage — "10", "10.5",
// "2.25" — and returns it in basis points (10% = 1000 bips) with no float in
// sight: a percentage to two places scaled by one hundred is exactly the basis
// points. It refuses a rate over 100 per cent.
func ParsePercentBips(raw string) (int, error) {
	n, err := parseFixed(raw, moneyDecimals)
	if err != nil {
		return 0, err
	}
	if n > MaxBips {
		return 0, fmt.Errorf("%q is more than 100 per cent", raw)
	}
	return int(n), nil
}

// FormatPercent renders basis points as a percentage string for display and for
// pre-filling an input, trailing zeros trimmed: 1000 -> "10", 1050 -> "10.5".
func FormatPercent(bips int) string {
	neg := bips < 0
	if neg {
		bips = -bips
	}
	whole := bips / 100
	frac := bips % 100
	s := fmt.Sprintf("%d", whole)
	if frac != 0 {
		f := strings.TrimRight(fmt.Sprintf("%02d", frac), "0")
		s += "." + f
	}
	if neg {
		return "-" + s
	}
	return s
}

// ValueOf is the value of a quantity of work at a unit price: quantity times
// price, rounded to the nearest whole centavo, half away from zero. This is the
// only place quantity and money meet, and it is done in math/big so a contract
// of any realistic size cannot overflow an int64 part way through.
func ValueOf(qty Milliunits, price Centavos) Centavos {
	prod := new(big.Int).Mul(big.NewInt(int64(qty)), big.NewInt(int64(price)))
	return Centavos(divRoundHalfAway(prod, milliPerUnit))
}

// PercentOf applies a rate given in basis points (hundredths of a per cent:
// 1000 bips = 10%) to an amount, rounded half away from zero. Rates are stored
// as integer basis points so a retention of ten per cent is exactly ten per
// cent and not 0.1-the-float.
func PercentOf(amount Centavos, bips int) Centavos {
	prod := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(bips)))
	return Centavos(divRoundHalfAway(prod, 10000))
}

// RatioBips expresses part as basis points of whole (part/whole x 10000),
// rounded half away from zero, for a percentage shown to the operator. It is a
// display figure: the money arithmetic works in centavos, never from a rounded
// percentage. A whole of zero gives zero rather than a divide-by-zero.
func RatioBips(part, whole Centavos) int {
	if whole == 0 {
		return 0
	}
	prod := new(big.Int).Mul(big.NewInt(int64(part)), big.NewInt(10000))
	return int(divRoundHalfAway(prod, int64(whole)))
}

// ProportionOf returns amount scaled by the ratio part/whole, in centavos,
// rounded half away from zero and done in math/big so the intermediate product
// cannot overflow. It is used for the advance-payment recoupment, which is
// proportional to the value of work done. A whole of zero gives zero.
func ProportionOf(amount, part, whole Centavos) Centavos {
	if whole == 0 {
		return 0
	}
	prod := new(big.Int).Mul(big.NewInt(int64(amount)), big.NewInt(int64(part)))
	return Centavos(divRoundHalfAway(prod, int64(whole)))
}

// divRoundHalfAway divides n by the positive divisor d, rounding a half away
// from zero, and works for a negative n too.
func divRoundHalfAway(n *big.Int, d int64) int64 {
	div := big.NewInt(d)
	q := new(big.Int)
	r := new(big.Int)
	q.QuoRem(n, div, r) // truncates toward zero; r has the sign of n
	twice := new(big.Int).Abs(r)
	twice.Mul(twice, big.NewInt(2))
	if twice.Cmp(div) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64()
}

// FormatMoney renders centavos as a grouped decimal with two places, for
// display — "1,234,567.89", and "-1,234.50" for a deduction.
func FormatMoney(c Centavos) string {
	neg := c < 0
	n := int64(c)
	if neg {
		n = -n
	}
	whole := n / centavosPerPeso
	cents := n % centavosPerPeso
	out := fmt.Sprintf("%s.%02d", groupThousands(whole), cents)
	if neg {
		return "-" + out
	}
	return out
}

// FormatMoneyPlain renders centavos as a plain decimal with no grouping —
// "1234567.89" — for pre-filling a form input. It round-trips: the string this
// produces parses back through ParseMoney to the same centavos, so a value the
// tool writes into an edit form can always be saved again.
func FormatMoneyPlain(c Centavos) string {
	neg := c < 0
	n := int64(c)
	if neg {
		n = -n
	}
	out := fmt.Sprintf("%d.%02d", n/centavosPerPeso, n%centavosPerPeso)
	if neg {
		return "-" + out
	}
	return out
}

// FormatQty renders milliunits as a plain decimal, trailing zeros trimmed, so a
// whole quantity reads "150" and a fractional one "150.25". It round-trips
// through ParseQty.
func FormatQty(m Milliunits) string {
	neg := m < 0
	n := int64(m)
	if neg {
		n = -n
	}
	whole := n / milliPerUnit
	frac := n % milliPerUnit
	s := fmt.Sprintf("%d", whole)
	if frac != 0 {
		f := strings.TrimRight(fmt.Sprintf("%03d", frac), "0")
		s += "." + f
	}
	if neg {
		return "-" + s
	}
	return s
}

func groupThousands(n int64) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	lead := len(s) % 3
	if lead == 0 {
		lead = 3
	}
	b.WriteString(s[:lead])
	for i := lead; i < len(s); i += 3 {
		b.WriteByte(',')
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
