package testing

import (
	"bytes"
	"encoding/base64"
	"math"
	"testing"

	"github.com/aws/smithy-go/encoding/cbor"
)

func TestCompareCBOR(t *testing.T) {
	cases := map[string]struct {
		Expect, Actual cbor.Value
		ExpectErr      bool
	}{
		"float32 matches float64 of the same value": {
			Expect: cbor.Float32(2.5),
			Actual: cbor.Float64(2.5),
		},
		"float64 matches float32 of the same value": {
			Expect: cbor.Float64(2.5),
			Actual: cbor.Float32(2.5),
		},
		"float64 does not match a float32 that lost precision": {
			Expect:    cbor.Float64(1.889),
			Actual:    cbor.Float32(1.889),
			ExpectErr: true,
		},
		"float matches an integer of the same value": {
			Expect: cbor.Float32(256),
			Actual: cbor.Uint(256),
		},
		"negative float matches a negative integer of the same value": {
			Expect: cbor.Float64(-256),
			Actual: cbor.NegInt(256),
		},
		"float does not match a different integer": {
			Expect:    cbor.Float64(256.5),
			Actual:    cbor.Uint(256),
			ExpectErr: true,
		},
		"negative zero does not match integer zero": {
			Expect:    cbor.Float64(math.Copysign(0, -1)),
			Actual:    cbor.Uint(0),
			ExpectErr: true,
		},
		"negative zero does not match positive zero": {
			Expect:    cbor.Float64(math.Copysign(0, -1)),
			Actual:    cbor.Float64(0),
			ExpectErr: true,
		},
		"NaN matches NaN of another width": {
			Expect: cbor.Float32(float32(math.NaN())),
			Actual: cbor.Float64(math.NaN()),
		},
		"NaN does not match an integer": {
			Expect:    cbor.Float64(math.NaN()),
			Actual:    cbor.Uint(0),
			ExpectErr: true,
		},
		"integer does not match a float of the same value": {
			Expect:    cbor.Uint(5),
			Actual:    cbor.Float64(5),
			ExpectErr: true,
		},
		"long does not match the double it rounds to": {
			Expect:    cbor.NegInt(9007199254740993),
			Actual:    cbor.Float64(-9007199254740992),
			ExpectErr: true,
		},
		"long does not match a different long": {
			Expect:    cbor.NegInt(9007199254740993),
			Actual:    cbor.NegInt(9007199254740992),
			ExpectErr: true,
		},
		"epoch timestamp integer matches a float of the same value": {
			Expect: &cbor.Tag{ID: 1, Value: cbor.Uint(1609504496)},
			Actual: &cbor.Tag{ID: 1, Value: cbor.Float64(1609504496)},
		},
		"epoch timestamp integer does not match a fractional float": {
			Expect:    &cbor.Tag{ID: 1, Value: cbor.Uint(1609504496)},
			Actual:    &cbor.Tag{ID: 1, Value: cbor.Float64(1609504496.5)},
			ExpectErr: true,
		},
		"epoch timestamp does not match an untagged value": {
			Expect:    &cbor.Tag{ID: 1, Value: cbor.Uint(1609504496)},
			Actual:    cbor.Uint(1609504496),
			ExpectErr: true,
		},
		"bignum tag keeps strict integer comparison": {
			Expect:    &cbor.Tag{ID: 4, Value: cbor.List{cbor.NegInt(1), cbor.Uint(25)}},
			Actual:    &cbor.Tag{ID: 4, Value: cbor.List{cbor.NegInt(1), cbor.Float64(25)}},
			ExpectErr: true,
		},
		"floats nested in a map": {
			Expect: cbor.Map{"doubles": cbor.List{cbor.Float32(1.5), cbor.Float32(2.25)}},
			Actual: cbor.Map{"doubles": cbor.List{cbor.Float64(1.5), cbor.Float64(2.25)}},
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			expect64 := base64.StdEncoding.EncodeToString(cbor.Encode(c.Expect))
			err := CompareCBOR(bytes.NewReader(cbor.Encode(c.Actual)), expect64)
			if c.ExpectErr && err == nil {
				t.Fatalf("expect error, got none")
			}
			if !c.ExpectErr && err != nil {
				t.Fatalf("expect no error, got %v", err)
			}
		})
	}
}
