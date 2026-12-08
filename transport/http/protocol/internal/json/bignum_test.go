package json

import (
	"math/big"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/internal/bignum"
	"github.com/aws/smithy-go/prelude"
)

func bignumSchema() (root, intMember, decMember *smithy.Schema) {
	root = smithy.NewSchema(smithy.ShapeID{Namespace: "com.test", Name: "Nums"},
		smithy.ShapeTypeStructure, 2)
	intMember = root.AddMember("i", prelude.BigInteger)
	decMember = root.AddMember("d", prelude.BigDecimal)
	return root, intMember, decMember
}

func mustInt(t *testing.T, s string) *big.Int {
	t.Helper()
	n, err := bignum.ParseInteger([]byte(s))
	if err != nil {
		t.Fatalf("ParseInteger(%q): %v", s, err)
	}
	return n
}

func mustDecimal(t *testing.T, s string) *smithy.BigDecimal {
	t.Helper()
	d, err := bignum.ParseDecimal([]byte(s))
	if err != nil {
		t.Fatalf("ParseDecimal(%q): %v", s, err)
	}
	return &d
}

// awsJson/restJson1 keep arbitrary-precision numbers as JSON numbers.
func TestWriteBignum_AsJSONNumber(t *testing.T) {
	root, im, dm := bignumSchema()

	s := NewShapeSerializer()
	defer s.Close()
	s.WriteStruct(root)
	s.WriteBigInt(im, mustInt(t, "9223372036854775808"))
	s.WriteBigDecimal(dm, mustDecimal(t, "0.100000000000000000000001"))
	s.CloseStruct()

	want := `{"i":9223372036854775808,"d":0.100000000000000000000001}`
	if got := string(s.Bytes()); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// rpcv2Json requires arbitrary-precision numbers as JSON strings.
func TestWriteBignum_AsJSONString(t *testing.T) {
	root, im, dm := bignumSchema()

	s := NewShapeSerializer(func(o *Options) {
		o.UseStringForArbitraryPrecision = true
	})
	defer s.Close()
	s.WriteStruct(root)
	s.WriteBigInt(im, mustInt(t, "9223372036854775808"))
	s.WriteBigDecimal(dm, mustDecimal(t, "0.100000000000000000000001"))
	s.CloseStruct()

	want := `{"i":"9223372036854775808","d":"0.100000000000000000000001"}`
	if got := string(s.Bytes()); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// The mantissa/exponent decomposition must reproduce the same decimal text on
// the wire, including scale (a trailing fractional zero survives, and a
// negative scale is written with an exponent so it is not lost).
func TestWriteBignum_PreservesScale(t *testing.T) {
	for _, v := range []string{
		"1.50",
		"100000000000000000000001.0",
		"0.0015",
		"-1E-24",
		"1.2300E-2000",
		"1E+12",
		"0.00",
		"1E+2147483648",
		"1E-2147483649",
	} {
		t.Run(v, func(t *testing.T) {
			root, _, dm := bignumSchema()

			s := NewShapeSerializer()
			defer s.Close()
			s.WriteStruct(root)
			s.WriteBigDecimal(dm, mustDecimal(t, v))
			s.CloseStruct()

			want := `{"d":` + v + `}`
			if got := string(s.Bytes()); got != want {
				t.Errorf("got %s, want %s", got, want)
			}
		})
	}
}

// A bigDecimal in exponent notation reads back with its coefficient and scale
// intact, whether it arrives as a JSON number or a JSON string.
func TestReadBigDecimal_ExponentNotation(t *testing.T) {
	for _, tt := range []struct {
		text     string
		mantissa string
		exp      int64
	}{
		{"1.2300E-2000", "12300", -2004},
		{"-1E-24", "-1", -24},
		{"1E+12", "1", 12},
		{"1E+2147483648", "1", 2147483648},
		{"1E-2147483649", "1", -2147483649},
	} {
		for _, body := range []string{`{"d":` + tt.text + `}`, `{"d":"` + tt.text + `"}`} {
			t.Run(body, func(t *testing.T) {
				root, _, _ := bignumSchema()

				d := NewShapeDeserializer([]byte(body))
				defer d.Close()

				var got *smithy.BigDecimal
				err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
					return d.ReadBigDecimal(m, &got)
				})
				if err != nil {
					t.Fatalf("deserialize: %v", err)
				}
				if got.Mantissa.String() != tt.mantissa || got.Exp != tt.exp {
					t.Errorf("got {%s,%d}, want {%s,%d}", got.Mantissa, got.Exp, tt.mantissa, tt.exp)
				}
			})
		}
	}
}

// Deserialization accepts both encodings regardless of the setting, since the
// setting governs what this codec writes, not what a peer may send.
func TestReadBignum_AcceptsNumberAndString(t *testing.T) {
	for name, body := range map[string]string{
		"numbers": `{"i":9223372036854775808,"d":0.100000000000000000000001}`,
		"strings": `{"i":"9223372036854775808","d":"0.100000000000000000000001"}`,
	} {
		t.Run(name, func(t *testing.T) {
			root, _, _ := bignumSchema()

			d := NewShapeDeserializer([]byte(body))
			defer d.Close()

			var gotInt *big.Int
			var gotDec *smithy.BigDecimal
			err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
				switch m.MemberName() {
				case "i":
					return d.ReadBigInt(m, &gotInt)
				case "d":
					return d.ReadBigDecimal(m, &gotDec)
				}
				return nil
			})
			if err != nil {
				t.Fatalf("deserialize: %v", err)
			}

			if got, want := gotInt.String(), "9223372036854775808"; got != want {
				t.Errorf("bigInteger: got %s, want %s", got, want)
			}
			wantDec := mustDecimal(t, "0.100000000000000000000001")
			if gotDec.Mantissa.Cmp(wantDec.Mantissa) != 0 || gotDec.Exp != wantDec.Exp {
				t.Errorf("bigDecimal: got {%s,%d}, want {%s,%d}",
					gotDec.Mantissa, gotDec.Exp, wantDec.Mantissa, wantDec.Exp)
			}
		})
	}
}

// A token that is neither a JSON number nor a JSON string cannot hold decimal
// text at all, so it is still rejected structurally.
func TestReadBignum_RejectsNonTextualTokens(t *testing.T) {
	for name, body := range map[string]string{
		"bool":   `{"i":true}`,
		"object": `{"i":{}}`,
		"array":  `{"i":[]}`,
	} {
		t.Run(name, func(t *testing.T) {
			root, _, _ := bignumSchema()

			d := NewShapeDeserializer([]byte(body))
			defer d.Close()

			var got *big.Int
			err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
				return d.ReadBigInt(m, &got)
			})
			if err == nil {
				t.Errorf("expected error for %s", body)
			}
		})
	}
}

// A value can now only be held as a valid *big.Int / smithy.BigDecimal, so
// content that isn't well-formed decimal text is a deserialize error rather
// than something to pass through. Content that IS well-formed but written in
// a non-canonical form (leading zeros, a leading '+') parses to the correct
// numeric value, resolving the rpcv2Json ABNF conformance question: there is
// no verbatim byte passthrough left to be non-conformant.
func TestReadBignum_NormalizesOnParse(t *testing.T) {
	for _, tt := range []struct {
		name, body, want string
	}{
		{name: "leading zeros", body: `{"i":"007"}`, want: "7"},
		{name: "leading plus", body: `{"i":"+42"}`, want: "42"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, _, _ := bignumSchema()

			d := NewShapeDeserializer([]byte(tt.body))
			defer d.Close()

			var got *big.Int
			if err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
				return d.ReadBigInt(m, &got)
			}); err != nil {
				t.Fatalf("deserialize: %v", err)
			}
			if got.String() != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A bigInteger of 4,300 nines and a bigDecimal with that coefficient at scale 2
// round trip exactly under both JSON encodings.
func TestBignumDigitLimitBoundaryRoundTrip(t *testing.T) {
	nines := strings.Repeat("9", 4300)
	i := mustInt(t, "-"+nines)
	d := mustDecimal(t, "-"+nines+"E-2")

	for name, opts := range map[string]func(*Options){
		"number": func(*Options) {},
		"string": func(o *Options) { o.UseStringForArbitraryPrecision = true; o.StrictArbitraryPrecision = true },
	} {
		t.Run(name, func(t *testing.T) {
			root, im, dm := bignumSchema()

			s := NewShapeSerializer(opts)
			defer s.Close()
			s.WriteStruct(root)
			s.WriteBigInt(im, i)
			s.WriteBigDecimal(dm, d)
			s.CloseStruct()

			de := NewShapeDeserializer(s.Bytes(), opts)
			defer de.Close()

			var gotInt *big.Int
			var gotDec *smithy.BigDecimal
			err := de.DirectReadStruct(root, func(m *smithy.Schema) error {
				if m.MemberName() == "i" {
					return de.ReadBigInt(m, &gotInt)
				}
				return de.ReadBigDecimal(m, &gotDec)
			})
			if err != nil {
				t.Fatalf("deserialize: %v", err)
			}
			if gotInt.Cmp(i) != 0 {
				t.Errorf("bigInteger did not round trip")
			}
			if gotDec.Mantissa.Cmp(d.Mantissa) != 0 || gotDec.Exp != -2 {
				t.Errorf("bigDecimal: got exp %d, want -2", gotDec.Exp)
			}
		})
	}
}

// A value with too many digits is not written. The serializer records the
// first such error and keeps accepting writes.
func TestWriteBignum_DigitLimitRecordsError(t *testing.T) {
	root, im, dm := bignumSchema()
	tooBig := new(big.Int).Exp(big.NewInt(10), big.NewInt(4300), nil)

	s := NewShapeSerializer()
	defer s.Close()
	s.WriteStruct(root)
	s.WriteBigInt(im, tooBig)
	s.WriteBigDecimal(dm, &smithy.BigDecimal{Mantissa: tooBig})
	s.WriteBigDecimal(dm, mustDecimal(t, "1.5"))
	s.CloseStruct()

	if want := `{"d":1.5}`; string(s.Bytes()) != want {
		t.Errorf("got %s, want %s", s.Bytes(), want)
	}
	err := s.SerializationError()
	if err == nil || !strings.Contains(err.Error(), "bigInteger") {
		t.Errorf("SerializationError() = %v, want the first (bigInteger) error", err)
	}

	s2 := NewShapeSerializer()
	defer s2.Close()
	if err := s2.SerializationError(); err != nil {
		t.Errorf("reused serializer kept error: %v", err)
	}
}

// A non-nil bigDecimal with a nil Mantissa is not a valid number. It is
// reported, not written as null.
func TestWriteBigDecimal_NilMantissaRecordsError(t *testing.T) {
	root, _, dm := bignumSchema()

	s := NewShapeSerializer()
	defer s.Close()
	s.WriteStruct(root)
	s.WriteBigDecimal(dm, &smithy.BigDecimal{})
	s.CloseStruct()

	if want := `{}`; string(s.Bytes()) != want {
		t.Errorf("got %s, want %s", s.Bytes(), want)
	}
	if err := s.SerializationError(); err == nil {
		t.Error("SerializationError() = nil, want nil Mantissa error")
	}
}

// Text that does not denote a whole number is rejected for bigInteger, and
// text that does is accepted in exponent notation.
func TestReadBignum_Integer(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		want       string // empty if an error is expected
	}{
		{name: "exponent notation", body: `{"i":"12e2"}`, want: "1200"},
		{name: "number exponent notation", body: `{"i":12E2}`, want: "1200"},
		{name: "negative exponent whole", body: `{"i":"120E-1"}`, want: "12"},
		{name: "fraction", body: `{"i":"1.5"}`},
		{name: "negative exponent fraction", body: `{"i":"12E-1"}`},
		{name: "digit limit", body: `{"i":"` + strings.Repeat("9", 4301) + `"}`},
		{name: "exponent digit limit", body: `{"i":1E4300}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root, _, _ := bignumSchema()

			d := NewShapeDeserializer([]byte(tt.body))
			defer d.Close()

			var got *big.Int
			err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
				return d.ReadBigInt(m, &got)
			})
			if tt.want == "" {
				if err == nil {
					t.Errorf("expected error for %.60s", tt.body)
				}
				return
			}
			if err != nil {
				t.Fatalf("deserialize: %v", err)
			}
			if got.String() != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

// rpcv2Json requires the strings to match its numeric grammars.
func TestReadBignum_StrictGrammar(t *testing.T) {
	strict := func(o *Options) { o.StrictArbitraryPrecision = true }

	for _, tt := range []struct {
		body string
		ok   bool
	}{
		{`{"i":"-12"}`, true},
		{`{"i":"0"}`, true},
		{`{"i":"12E2"}`, false},
		{`{"i":"12.0"}`, false},
		{`{"i":"+5"}`, false},
		{`{"i":"012"}`, false},
		{`{"i":12}`, true},
		{`{"d":"-123.456e+7"}`, true},
		{`{"d":"1.2300E-2000"}`, true},
		{`{"d":".5"}`, false},
		{`{"d":"5."}`, false},
		{`{"d":"+5"}`, false},
		{`{"d":"1e"}`, false},
		{`{"d":1.5}`, true},
	} {
		t.Run(tt.body, func(t *testing.T) {
			root, _, _ := bignumSchema()

			d := NewShapeDeserializer([]byte(tt.body), strict)
			defer d.Close()

			var gotInt *big.Int
			var gotDec *smithy.BigDecimal
			err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
				if m.MemberName() == "i" {
					return d.ReadBigInt(m, &gotInt)
				}
				return d.ReadBigDecimal(m, &gotDec)
			})
			if tt.ok && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if !tt.ok && err == nil {
				t.Errorf("expected error")
			}
		})
	}
}

// The deserialized value must not alias the parse buffer, which is pooled and
// reused after Close.
func TestReadBignum_DoesNotAliasParseBuffer(t *testing.T) {
	root, _, _ := bignumSchema()
	body := []byte(`{"i":"9223372036854775808"}`)

	d := NewShapeDeserializer(body)
	var got *big.Int
	if err := d.DirectReadStruct(root, func(m *smithy.Schema) error {
		return d.ReadBigInt(m, &got)
	}); err != nil {
		t.Fatalf("deserialize: %v", err)
	}
	d.Close()

	// scribble over the source buffer; the retained value must be unaffected
	// (*big.Int copies digits out during parse, so this is really just
	// confirming ReadBigInt doesn't retain a slice into body)
	for i := range body {
		body[i] = 'x'
	}
	if want := "9223372036854775808"; got.String() != want {
		t.Errorf("value aliased its input: got %s, want %s", got, want)
	}
}
