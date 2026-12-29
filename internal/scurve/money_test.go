package scurve

import "testing"

func TestParseMoneyAcceptsGoodGrouping(t *testing.T) {
	cases := []struct {
		in   string
		want Centavos
	}{
		{"0", 0},
		{"0.00", 0},
		{"5", 500},
		{"5.5", 550},
		{"5.05", 505},
		{".5", 50},
		{"1234567.89", 123456789},
		{"1,234,567.89", 123456789}, // international grouping
		{"12,34,567.89", 123456789}, // Indian grouping, same value
		{"100,000", 10000000},
		{"1,000", 100000},
		{"10,00,000", 100000000}, // ten lakh, Indian
		{"15,000.00", 1500000},
	}
	for _, c := range cases {
		got, err := ParseMoney(c.in)
		if err != nil {
			t.Errorf("ParseMoney(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseMoney(%q) = %d centavos, want %d", c.in, got, c.want)
		}
	}
}

func TestParseMoneyRefusesMangledNumbers(t *testing.T) {
	// Every one of these was silently turned into the wrong number by some
	// tool that stripped commas without checking them. They must be refused.
	bad := []string{
		"1,5",      // not a thousands group
		"80,50",    // decimal comma dressed as a group
		"1,00,00",  // the "became Rs 10,000" bug
		"1,0000",   // four-digit tail
		"1,00",     // two-digit tail
		",500",     // empty leading group
		"500,",     // trailing comma
		"1,,000",   // empty middle group
		"12,3,456", // mixed group lengths
		"1.2.3",    // two decimal points
		"1.234",    // three places for money
		"-5",       // a sign
		"5 000",    // a space
		"P5",       // a currency letter
		"",         // blank
		".",        // a lone dot
		"abc",
	}
	for _, in := range bad {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("ParseMoney(%q) accepted it as %d; want an error", in, got)
		}
	}
}

func TestParseQtyPlacesAndGrouping(t *testing.T) {
	cases := []struct {
		in   string
		want Milliunits
	}{
		{"150", 150000},
		{"150.25", 150250},
		{"1,250.5", 1250500},
		{"0.125", 125},
	}
	for _, c := range cases {
		got, err := ParseQty(c.in)
		if err != nil {
			t.Errorf("ParseQty(%q) errored: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseQty(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	if _, err := ParseQty("1.2345"); err == nil {
		t.Error("ParseQty accepted four decimal places")
	}
}

func TestMoneyRoundTripThroughInputs(t *testing.T) {
	// Trap 25's round-trip: whatever the tool writes into an input must read
	// back through the parser to the same value.
	// Only non-negative amounts are ever written into an input (a unit price,
	// an advance, an assessed figure); a computed deduction is display-only.
	for _, c := range []Centavos{0, 5, 99, 100, 12345, 123456789, 50} {
		if got, err := ParseMoney(FormatMoneyPlain(c)); err != nil || got != c {
			t.Errorf("round-trip plain %d -> %q -> %d (err %v)", c, FormatMoneyPlain(c), got, err)
		}
		if got, err := ParseMoney(FormatMoney(c)); err != nil || got != c {
			t.Errorf("round-trip grouped %d -> %q -> %d (err %v)", c, FormatMoney(c), got, err)
		}
	}
	for _, m := range []Milliunits{0, 1, 150000, 150250, 1250500, 125} {
		if got, err := ParseQty(FormatQty(m)); err != nil || got != m {
			t.Errorf("round-trip qty %d -> %q -> %d (err %v)", m, FormatQty(m), got, err)
		}
	}
}

func TestValueOfRoundsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		qty   Milliunits
		price Centavos
		want  Centavos
	}{
		{150000, 100000, 15000000}, // 150 units @ 1000.00 = 150,000.00
		{1, 100000, 100},           // 0.001 unit @ 1000.00 = 1.00
		{1500, 1, 2},               // 1.5 * 0.01 = 0.015 -> 0.02 (half away)
		{2500, 1, 3},               // 2.5 * 0.01 = 0.025 -> 0.03 (half away, not banker's)
		{3333, 300, 1000},          // 3.333 * 3.00 = 9.999 -> 999.9 centavos -> 1000
		{123456, 98765, 12193132},  // 123.456 * 987.65 = 121,931.32 (12,193,131.84 centavos)
	}
	for _, c := range cases {
		got := ValueOf(c.qty, c.price)
		if got != c.want {
			t.Errorf("ValueOf(%d milli, %d centavos) = %d, want %d", c.qty, c.price, got, c.want)
		}
	}
	// 0.5 unit @ 0.01 = 0.005 peso = 0.5 centavo -> rounds to 1 centavo.
	if got := ValueOf(500, 1); got != 1 {
		t.Errorf("ValueOf(0.5, 0.01) = %d, want 1 (half away from zero)", got)
	}
}

func TestPercentOf(t *testing.T) {
	if got := PercentOf(15000000, 1000); got != 1500000 { // 10% of 150,000.00
		t.Errorf("PercentOf 10%% of 150000.00 = %d, want 1500000", got)
	}
	if got := PercentOf(12345, 1000); got != 1235 { // 10% of 123.45 = 12.345 -> 12.35
		t.Errorf("PercentOf 10%% of 123.45 = %d, want 1235", got)
	}
	if got := PercentOf(-10000, 1000); got != -1000 { // a deduction stays signed
		t.Errorf("PercentOf of a negative = %d, want -1000", got)
	}
}

func TestFormatMoneyGrouping(t *testing.T) {
	cases := []struct {
		in   Centavos
		want string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{150000, "1,500.00"},
		{123456789, "1,234,567.89"},
		{-123450, "-1,234.50"},
		{100000000000, "1,000,000,000.00"},
	}
	for _, c := range cases {
		if got := FormatMoney(c.in); got != c.want {
			t.Errorf("FormatMoney(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}
