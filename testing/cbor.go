package testing

import (
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"math/big"
	"reflect"

	"github.com/aws/smithy-go/internal/cbor"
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

	av, err := decodeCBOR(ap)
	if err != nil {
		return fmt.Errorf("decode actual: %w", err)
	}

	ep, err := base64.StdEncoding.DecodeString(expect64)
	if err != nil {
		return fmt.Errorf("decode expect64: %w", err)
	}

	ev, err := decodeCBOR(ep)
	if err != nil {
		return fmt.Errorf("decode expect: %w", err)
	}

	return cmpCBOR(ev, av, "<root>")
}

// matches smithy-rs default
const maxCBORDepth = 128

type (
	cborUint   uint64
	cborNegInt uint64 // the encoded argument n, the value is -1-n
	cborBytes  []byte
	cborString string
	cborList   []any
	cborMap    map[string]any
	cborBool   bool
	cborFloat  float64
	cborNull   struct{}
	cborUndef  struct{}
)

type cborTag struct {
	id    uint64
	value any
}

func decodeCBOR(p []byte) (any, error) {
	return readCBOR(cbor.NewScanner(p), 0)
}

func readCBOR(sc *cbor.Scanner, depth int) (any, error) {
	tok, err := sc.Next()
	if err != nil {
		return nil, err
	}
	return decodeCBORToken(sc, tok, depth)
}

func decodeCBORToken(sc *cbor.Scanner, tok cbor.Token, depth int) (any, error) {
	switch tok.Kind {
	case cbor.KindUint:
		return cborUint(tok.Uint), nil
	case cbor.KindNegInt:
		return cborNegInt(tok.Uint), nil
	case cbor.KindBytes:
		return cborBytes(tok.Bytes), nil
	case cbor.KindString:
		return cborString(tok.Bytes), nil
	case cbor.KindBool:
		return cborBool(tok.Bool), nil
	case cbor.KindNull:
		return cborNull{}, nil
	case cbor.KindUndefined:
		return cborUndef{}, nil
	case cbor.KindFloat:
		return cborFloat(tok.Float), nil
	case cbor.KindBreak:
		return nil, fmt.Errorf("unexpected break")
	}

	if depth >= maxCBORDepth {
		return nil, fmt.Errorf("max nesting depth exceeded")
	}

	switch tok.Kind {
	case cbor.KindArray:
		return readCBORList(sc, tok.Len, tok.Indefinite, depth)
	case cbor.KindMap:
		return readCBORMap(sc, tok.Len, tok.Indefinite, depth)
	default: // cbor.KindTag
		v, err := readCBOR(sc, depth+1)
		if err != nil {
			return nil, fmt.Errorf("decode value: %w", err)
		}
		return &cborTag{id: tok.Uint, value: v}, nil
	}
}

func readCBORList(sc *cbor.Scanner, n int, indefinite bool, depth int) (cborList, error) {
	l := cborList{}
	for i := 0; indefinite || i < n; i++ {
		tok, err := sc.Next()
		if err != nil {
			return nil, fmt.Errorf("decode item: %w", err)
		}
		if indefinite && tok.Kind == cbor.KindBreak {
			break
		}

		v, err := decodeCBORToken(sc, tok, depth+1)
		if err != nil {
			return nil, fmt.Errorf("decode item: %w", err)
		}
		l = append(l, v)
	}
	return l, nil
}

func readCBORMap(sc *cbor.Scanner, n int, indefinite bool, depth int) (cborMap, error) {
	m := cborMap{}
	for i := 0; indefinite || i < n; i++ {
		k, err := sc.Next()
		if err != nil {
			return nil, fmt.Errorf("decode key: %w", err)
		}
		if indefinite && k.Kind == cbor.KindBreak {
			break
		}
		if k.Kind != cbor.KindString {
			return nil, fmt.Errorf("unexpected map key of kind %d", k.Kind)
		}

		v, err := readCBOR(sc, depth+1)
		if err != nil {
			return nil, fmt.Errorf("decode value: %w", err)
		}
		m[string(k.Bytes)] = v
	}
	return m, nil
}

func cmpCBOR(e, a any, path string) error {
	switch v := e.(type) {
	case cborUint, cborNegInt, cborBytes, cborString, cborBool, cborNull, cborUndef:
		if !reflect.DeepEqual(e, a) {
			return fmt.Errorf("%s: %v != %v", path, e, a)
		}
		return nil
	case cborList:
		return cmpList(v, a, path)
	case cborMap:
		return cmpMap(v, a, path)
	case *cborTag:
		return cmpTag(v, a, path)
	case cborFloat:
		return cmpFloat(float64(v), a, path)
	default:
		return fmt.Errorf("%s: unrecognized variant %T", path, e)
	}
}

func cmpList(e cborList, a any, path string) error {
	av, ok := a.(cborList)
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

func cmpMap(e cborMap, a any, path string) error {
	av, ok := a.(cborMap)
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

func cmpTag(e *cborTag, a any, path string) error {
	av, ok := a.(*cborTag)
	if !ok {
		return fmt.Errorf("%s: %T != %T", path, e, a)
	}

	if e.id != av.id {
		return fmt.Errorf("%s: tag ID %d != %d", path, e.id, av.id)
	}

	// an epoch timestamp may be written as an integer or a float
	if e.id == 1 {
		if _, ok := asBigInt(e.value); ok {
			if f, ok := asFloat64(av.value); ok {
				return cmpFloat(f, e.value, path)
			}
		}
	}

	return cmpCBOR(e.value, av.value, path)
}

func cmpFloat(e float64, a any, path string) error {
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
		return fmt.Errorf("%s: %T != %T", path, cborFloat(e), a)
	}
	if math.IsNaN(e) || math.IsInf(e, 0) || (e == 0 && math.Signbit(e)) {
		return fmt.Errorf("%s: %v != %v", path, e, n)
	}
	if new(big.Float).SetInt(n).Cmp(big.NewFloat(e)) != 0 {
		return fmt.Errorf("%s: %v != %v", path, e, n)
	}
	return nil
}

func asFloat64(v any) (float64, bool) {
	f, ok := v.(cborFloat)
	return float64(f), ok
}

func asBigInt(v any) (*big.Int, bool) {
	switch n := v.(type) {
	case cborUint:
		return new(big.Int).SetUint64(uint64(n)), true
	case cborNegInt:
		neg := new(big.Int).SetUint64(uint64(n))
		neg.Add(neg, big.NewInt(1))
		return neg.Neg(neg), true
	}
	return nil, false
}
