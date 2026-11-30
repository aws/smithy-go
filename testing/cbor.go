package testing

import (
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"math/big"
	"reflect"

	"github.com/aws/smithy-go/encoding/cbor"
)

// CompareCBOR checks whether two CBOR values are equivalent.
//
// The function signature is tailored for use in smithy protocol tests, where
// the expected encoding is given in base64, and the actual value to check is
// passed from the mock HTTP request body.
//
// Floating-point values are compared by value rather than by encoding: an
// expected float matches a float32, float64 or integer that holds exactly the
// same value. Inside a tag 1 (epoch timestamp), an expected integer also
// matches a float of exactly the same value. All other integers must be
// integers.
func CompareCBOR(actual io.Reader, expect64 string) error {
	ap, err := io.ReadAll(actual)
	if err != nil {
		return fmt.Errorf("read actual: %w", err)
	}

	av, err := cbor.Decode(ap)
	if err != nil {
		return fmt.Errorf("decode actual: %w", err)
	}

	ep, err := base64.StdEncoding.DecodeString(expect64)
	if err != nil {
		return fmt.Errorf("decode expect64: %w", err)
	}

	ev, err := cbor.Decode(ep)
	if err != nil {
		return fmt.Errorf("decode expect: %w", err)
	}

	return cmpCBOR(ev, av, "<root>")
}

func cmpCBOR(e, a cbor.Value, path string) error {
	switch v := e.(type) {
	case cbor.Uint, cbor.NegInt, cbor.Slice, cbor.String, cbor.Bool, *cbor.Nil, *cbor.Undefined:
		if !reflect.DeepEqual(e, a) {
			return fmt.Errorf("%s: %v != %v", path, e, a)
		}
		return nil
	case cbor.List:
		return cmpList(v, a, path)
	case cbor.Map:
		return cmpMap(v, a, path)
	case *cbor.Tag:
		return cmpTag(v, a, path)
	case cbor.Float32:
		return cmpFloat(float64(v), a, path)
	case cbor.Float64:
		return cmpFloat(float64(v), a, path)
	default:
		return fmt.Errorf("%s: unrecognized variant %T", path, e)
	}
}

func cmpList(e cbor.List, a cbor.Value, path string) error {
	av, ok := a.(cbor.List)
	if !ok {
		return fmt.Errorf("%s: %T != %T", path, e, a)
	}

	if len(e) != len(av) {
		return fmt.Errorf("%s: length %d != %d", path, len(e), len(av))
	}

	for i := 0; i < len(e); i++ {
		ipath := fmt.Sprintf("%s[%d]", path, i)
		if err := cmpCBOR(e[i], av[i], ipath); err != nil {
			return err
		}
	}
	return nil
}

func cmpMap(e cbor.Map, a cbor.Value, path string) error {
	av, ok := a.(cbor.Map)
	if !ok {
		return fmt.Errorf("%s: %T != %T", path, e, a)
	}

	if len(e) != len(av) {
		return fmt.Errorf("%s: length %d != %d", path, len(e), len(av))
	}

	for k, ev := range e {
		avv, ok := av[k]
		if !ok {
			return fmt.Errorf("%s: missing key %s", path, k)
		}

		kpath := fmt.Sprintf("%s[%q]", path, k)
		if err := cmpCBOR(ev, avv, kpath); err != nil {
			return err
		}
	}
	return nil
}

func cmpTag(e *cbor.Tag, a cbor.Value, path string) error {
	av, ok := a.(*cbor.Tag)
	if !ok {
		return fmt.Errorf("%s: %T != %T", path, e, a)
	}

	if e.ID != av.ID {
		return fmt.Errorf("%s: tag ID %d != %d", path, e.ID, av.ID)
	}

	// an epoch timestamp may be written as an integer or a float
	if e.ID == 1 {
		if _, ok := asBigInt(e.Value); ok {
			if f, ok := asFloat64(av.Value); ok {
				return cmpFloat(f, e.Value, path)
			}
		}
	}

	return cmpCBOR(e.Value, av.Value, path)
}

func cmpFloat(e float64, a cbor.Value, path string) error {
	if f, ok := asFloat64(a); ok {
		if math.IsNaN(e) || math.IsNaN(f) {
			if math.IsNaN(e) != math.IsNaN(f) {
				return fmt.Errorf("%s: NaN: %v != %v", path, e, f)
			}
			return nil
		}
		if math.Float64bits(e) != math.Float64bits(f) {
			return fmt.Errorf("%s: %v != %v", path, e, f)
		}
		return nil
	}

	n, ok := asBigInt(a)
	if !ok {
		return fmt.Errorf("%s: %T != %T", path, cbor.Float64(e), a)
	}
	if math.IsNaN(e) || math.IsInf(e, 0) || (e == 0 && math.Signbit(e)) {
		return fmt.Errorf("%s: %v != %v", path, e, n)
	}
	if new(big.Float).SetInt(n).Cmp(big.NewFloat(e)) != 0 {
		return fmt.Errorf("%s: %v != %v", path, e, n)
	}
	return nil
}

func asFloat64(v cbor.Value) (float64, bool) {
	switch f := v.(type) {
	case cbor.Float32:
		return float64(f), true
	case cbor.Float64:
		return float64(f), true
	}
	return 0, false
}

func asBigInt(v cbor.Value) (*big.Int, bool) {
	switch n := v.(type) {
	case cbor.Uint:
		return new(big.Int).SetUint64(uint64(n)), true
	case cbor.NegInt:
		// NegInt(0) is the wraparound value -2^64
		if n == 0 {
			return new(big.Int).Neg(new(big.Int).Lsh(big.NewInt(1), 64)), true
		}
		return new(big.Int).Neg(new(big.Int).SetUint64(uint64(n))), true
	}
	return nil, false
}
