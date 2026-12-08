package bignum

import (
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
)

// The parse must be exact and scale-preserving, since it is the only
// lossy-looking step in the otherwise text-verbatim pipeline.
func TestDecimalRoundTrip(t *testing.T) {
	for _, tt := range []struct {
		in           string
		wantMantissa string
		wantExponent int64
		wantText     string // differs from in only where notation is normalized
	}{
		{in: "1.5", wantMantissa: "15", wantExponent: -1, wantText: "1.5"},
		{in: "-1.5", wantMantissa: "-15", wantExponent: -1, wantText: "-1.5"},

		// scale is information: a trailing zero must survive
		{in: "1.50", wantMantissa: "150", wantExponent: -2, wantText: "1.50"},
		{in: "100000000000000000000001.0", wantMantissa: "1000000000000000000000010", wantExponent: -1,
			wantText: "100000000000000000000001.0"},

		{in: "0.100000000000000000000001", wantMantissa: "100000000000000000000001", wantExponent: -24,
			wantText: "0.100000000000000000000001"},
		{in: "-0.100000000000000000000001", wantMantissa: "-100000000000000000000001", wantExponent: -24,
			wantText: "-0.100000000000000000000001"},

		{in: "42", wantMantissa: "42", wantExponent: 0, wantText: "42"},
		{in: "0", wantMantissa: "0", wantExponent: 0, wantText: "0"},
		{in: "9223372036854775808", wantMantissa: "9223372036854775808", wantExponent: 0,
			wantText: "9223372036854775808"},

		// exponent notation folds into the exponent, and a positive exponent
		// is written back in scientific notation so the scale survives
		{in: "1.5e-3", wantMantissa: "15", wantExponent: -4, wantText: "0.0015"},
		{in: "1.5E3", wantMantissa: "15", wantExponent: 2, wantText: "1.5E+3"},
		{in: "1e3", wantMantissa: "1", wantExponent: 3, wantText: "1E+3"},
		{in: "1E+12", wantMantissa: "1", wantExponent: 12, wantText: "1E+12"},
		{in: "1.2300E-2000", wantMantissa: "12300", wantExponent: -2004, wantText: "1.2300E-2000"},
		{in: "0E-10", wantMantissa: "0", wantExponent: -10, wantText: "0E-10"},
		{in: "-0.00", wantMantissa: "0", wantExponent: -2, wantText: "0.00"},
		{in: "0.000001", wantMantissa: "1", wantExponent: -6, wantText: "0.000001"},
		{in: "0.0000001", wantMantissa: "1", wantExponent: -7, wantText: "1E-7"},
		{in: "12300e-4", wantMantissa: "12300", wantExponent: -4, wantText: "1.2300"},

		// the scale range covers signed 32-bit and beyond
		{in: "1E-2147483648", wantMantissa: "1", wantExponent: -2147483648, wantText: "1E-2147483648"},
		{in: "1E+2147483647", wantMantissa: "1", wantExponent: 2147483647, wantText: "1E+2147483647"},
		{in: "1E+2147483648", wantMantissa: "1", wantExponent: 2147483648, wantText: "1E+2147483648"},
		{in: "1E-2147483649", wantMantissa: "1", wantExponent: -2147483649, wantText: "1E-2147483649"},
		{in: "1E-9223372036854775808", wantMantissa: "1", wantExponent: math.MinInt64,
			wantText: "1E-9223372036854775808"},
		{in: "1E+9223372036854775807", wantMantissa: "1", wantExponent: math.MaxInt64,
			wantText: "1E+9223372036854775807"},

		// a fraction shorter than its scale pads with leading zeros
		{in: "0.001", wantMantissa: "1", wantExponent: -3, wantText: "0.001"},
		{in: "-0.001", wantMantissa: "-1", wantExponent: -3, wantText: "-0.001"},
	} {
		t.Run(tt.in, func(t *testing.T) {
			d, err := ParseDecimal([]byte(tt.in))
			if err != nil {
				t.Fatalf("ParseDecimal(%q): %v", tt.in, err)
			}
			if got := d.Mantissa.String(); got != tt.wantMantissa {
				t.Errorf("mantissa: got %s, want %s", got, tt.wantMantissa)
			}
			if d.Exp != tt.wantExponent {
				t.Errorf("exponent: got %d, want %d", d.Exp, tt.wantExponent)
			}

			text, err := FormatDecimal(d)
			if err != nil {
				t.Fatalf("FormatDecimal: %v", err)
			}
			if got := string(text); got != tt.wantText {
				t.Errorf("round trip: got %q, want %q", got, tt.wantText)
			}
		})
	}
}

func TestParseDecimal_Rejects(t *testing.T) {
	for _, in := range []string{
		"", "abc", "1.2.3", "1e", "1e+", "0x10", "1_000", "--1", "Inf", "NaN",
		"1e9223372036854775808",    // exponent overflows int64
		"1e-9223372036854775809",   // exponent overflows int64
		"1.5e-9223372036854775808", // one fraction digit pushes exp below int64
	} {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseDecimal([]byte(in)); err == nil {
				t.Errorf("ParseDecimal(%q) = nil error, want error", in)
			}
		})
	}
}

func TestFormatDecimal_OutputIndependentOfExponent(t *testing.T) {
	for _, exp := range []int64{math.MinInt64, -1 << 31, -1 << 24, 1 << 24, 1 << 31, math.MaxInt64} {
		text, err := FormatDecimal(smithy.BigDecimal{Mantissa: big.NewInt(1), Exp: exp})
		if err != nil {
			t.Fatalf("FormatDecimal(Exp=%d): %v", exp, err)
		}
		if len(text) > 32 {
			t.Errorf("FormatDecimal(Exp=%d) wrote %d bytes", exp, len(text))
		}

		back, err := ParseDecimal(text)
		if err != nil {
			t.Fatalf("ParseDecimal(%q): %v", text, err)
		}
		if back.Exp != exp || back.Mantissa.Cmp(big.NewInt(1)) != 0 {
			t.Errorf("Exp=%d: %q reads back as %v e%d", exp, text, back.Mantissa, back.Exp)
		}
	}
}

func TestFormatDecimal_RejectsNilMantissa(t *testing.T) {
	if _, err := FormatDecimal(smithy.BigDecimal{}); err == nil {
		t.Error("expected error for nil Mantissa")
	}
}

func TestIntegerRoundTrip(t *testing.T) {
	for _, in := range []string{
		"0", "1", "-1", "42", "-42",
		"9223372036854775807", "9223372036854775808",
		"-9223372036854775808", "-9223372036854775809",
		"18446744073709551616", "-18446744073709551617",
		"123456789012345678901234567890123456789012345678901234567890",
		"-123456789012345678901234567890123456789012345678901234567890",
	} {
		t.Run(in, func(t *testing.T) {
			n, err := ParseInteger([]byte(in))
			if err != nil {
				t.Fatalf("ParseInteger: %v", err)
			}
			got, err := FormatInteger(n)
			if err != nil {
				t.Fatalf("FormatInteger: %v", err)
			}
			if string(got) != in {
				t.Errorf("got %s, want %s", got, in)
			}
		})
	}
}

func TestParseInteger_Rejects(t *testing.T) {
	for _, in := range []string{"", "abc", "1.5", "12E-1", "1E-1", "0x10", "1_0", " 5", "1e", "E5"} {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseInteger([]byte(in)); err == nil {
				t.Errorf("ParseInteger(%q) = nil error, want error", in)
			}
		})
	}
}

func TestParseInteger_ExtremeNegativeExponent(t *testing.T) {
	for _, in := range []string{
		"15E-9223372036854775808",
		"1E-9223372036854775808",
		"1.5E-9223372036854775808",
		"0.5E-9223372036854775807",
	} {
		t.Run(in, func(t *testing.T) {
			_, err := ParseInteger([]byte(in))
			if err == nil || !strings.Contains(err.Error(), "not a whole number") {
				t.Errorf("ParseInteger(%q) = %v, want not a whole number error", in, err)
			}
		})
	}
}

func TestParseInteger_ExponentNotation(t *testing.T) {
	for _, tt := range []struct {
		in   string
		want string
	}{
		{"12E2", "1200"},
		{"12e2", "1200"},
		{"-12E+2", "-1200"},
		{"120E-1", "12"},
		{"1200E-2", "12"},
		{"1.5E1", "15"},
		{"12.0", "12"},
		{"0E999999999999999", "0"},
		{"0.000E-5", "0"},
		{"1E" + "4299", "1" + strings.Repeat("0", 4299)},
	} {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseInteger([]byte(tt.in))
			if err != nil {
				t.Fatalf("ParseInteger(%q): %v", tt.in, err)
			}
			if got.String() != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestParseInteger_DigitLimit(t *testing.T) {
	nines := strings.Repeat("9", MaxConversionDigits)

	for _, in := range []string{nines, "-" + nines, "0000" + nines, "1E4299", nines + "E0", "1" + strings.Repeat("0", 4299) + ".0"} {
		if _, err := ParseInteger([]byte(in)); err != nil {
			t.Errorf("ParseInteger(%.20q len %d): %v", in, len(in), err)
		}
	}

	for _, in := range []string{
		nines + "9",
		"-" + nines + "9",
		"1E4300",
		"1E5000",
		"1E9223372036854775807",
		"1" + strings.Repeat("0", MaxConversionDigits),
		nines + "E1",
	} {
		if _, err := ParseInteger([]byte(in)); err == nil {
			t.Errorf("ParseInteger(%.20q len %d) = nil error, want digit limit error", in, len(in))
		}
	}
}

func TestParseDecimal_DigitLimit(t *testing.T) {
	nines := strings.Repeat("9", MaxConversionDigits)

	for _, in := range []string{nines, "-" + nines, "-" + nines + "E-2", nines[:MaxConversionDigits-2] + ".99", "0." + nines} {
		d, err := ParseDecimal([]byte(in))
		if err != nil {
			t.Errorf("ParseDecimal(%.20q len %d): %v", in, len(in), err)
			continue
		}
		out, err := FormatDecimal(d)
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParseDecimal(out)
		if err != nil || back.Mantissa.Cmp(d.Mantissa) != 0 || back.Exp != d.Exp {
			t.Errorf("ParseDecimal(%.20q) does not round trip: err=%v", in, err)
		}
	}

	for _, in := range []string{nines + "9", "-" + nines + "9E-2", nines + ".9"} {
		if _, err := ParseDecimal([]byte(in)); err == nil {
			t.Errorf("ParseDecimal(%.20q len %d) = nil error, want digit limit error", in, len(in))
		}
	}
}

func TestParseStrict(t *testing.T) {
	for _, in := range []string{"0", "-0", "1", "-1", "9223372036854775808", "-123456789012345678901234567890"} {
		if _, err := ParseIntegerStrict([]byte(in)); err != nil {
			t.Errorf("ParseIntegerStrict(%q): %v", in, err)
		}
	}
	for _, in := range []string{"", "+1", "01", "-01", "00", "1.0", "12.0", "12E2", "12e2", "1e-1", " 1", "1 ", "-", "--1"} {
		if _, err := ParseIntegerStrict([]byte(in)); err == nil {
			t.Errorf("ParseIntegerStrict(%q) = nil error, want error", in)
		}
	}

	for _, in := range []string{"0", "-0.00", "123.456", "1E5", "1e+5", "1.2300E-2000", "-1E-2147483648", "0.5"} {
		if _, err := ParseDecimalStrict([]byte(in)); err != nil {
			t.Errorf("ParseDecimalStrict(%q): %v", in, err)
		}
	}
	for _, in := range []string{"", "+1", "01", ".5", "5.", "1.", "1.e5", "1e", "1e+", "1E 5", " 1", "1.5.5", "1e5.5", "Inf", "NaN"} {
		if _, err := ParseDecimalStrict([]byte(in)); err == nil {
			t.Errorf("ParseDecimalStrict(%q) = nil error, want error", in)
		}
	}
}

func TestFormat_DigitLimit(t *testing.T) {
	nines := strings.Repeat("9", MaxConversionDigits)
	ok, _ := new(big.Int).SetString(nines, 10)
	tooBig := new(big.Int).Add(ok, big.NewInt(1))

	for _, v := range []*big.Int{ok, new(big.Int).Neg(ok), big.NewInt(0)} {
		if _, err := FormatInteger(v); err != nil {
			t.Errorf("FormatInteger(%.20s...): %v", v, err)
		}
		if _, err := FormatDecimal(smithy.BigDecimal{Mantissa: v, Exp: -2}); err != nil {
			t.Errorf("FormatDecimal(%.20s...): %v", v, err)
		}
	}

	for _, v := range []*big.Int{tooBig, new(big.Int).Neg(tooBig)} {
		if _, err := FormatInteger(v); err == nil {
			t.Errorf("FormatInteger(%.20s...) = nil error, want digit limit error", v)
		}
		if _, err := FormatDecimal(smithy.BigDecimal{Mantissa: v}); err == nil {
			t.Errorf("FormatDecimal(%.20s...) = nil error, want digit limit error", v)
		}
	}
}
