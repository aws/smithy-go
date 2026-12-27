package cbor

import (
	"bytes"
	"errors"
	"testing"

	smithycbor "github.com/aws/smithy-go/encoding/cbor"
)

// errorInfoViaDecode is the implementation of GetProtocolErrorInfo that
// predates Scanner, kept as the reference for what it must return.
func errorInfoViaDecode(p []byte) (typ, message string, err error) {
	v, err := smithycbor.Decode(p)
	if err != nil {
		return "", "", err
	}

	m, ok := v.(smithycbor.Map)
	if !ok {
		return "", "", nil
	}

	if t, ok := m["__type"].(smithycbor.String); ok {
		typ = string(t)
	}
	if msg, ok := m["message"].(smithycbor.String); ok {
		message = string(msg)
	}
	return typ, message, nil
}

func errorInfoSeeds() [][]byte {
	seeds := [][]byte{
		nil,
		{},
		{0xa0},
		{0xbf, 0xff},
		{0xbf},
		{0x80},
		{0x01},
		{0xf6},
		{0xa1, 0x01, 0x02},
		{0xa1},
		{0xa2, 0x61, 'a'},
		smithycbor.Encode(smithycbor.Map{}),
		smithycbor.Encode(smithycbor.Map{
			"__type":  smithycbor.String("com.example#Boom"),
			"message": smithycbor.String("it broke"),
		}),
		smithycbor.Encode(smithycbor.Map{
			"__type": smithycbor.String("com.example#Boom"),
			"extra": smithycbor.List{
				smithycbor.Map{"a": smithycbor.Float64(1.5)},
				smithycbor.Tag{ID: 1, Value: smithycbor.Uint(5)},
				smithycbor.Slice{1, 2, 3},
				&smithycbor.Nil{},
			},
			"message": smithycbor.String("it broke"),
		}),
		smithycbor.Encode(smithycbor.Map{
			"__type":  smithycbor.Uint(1),
			"message": smithycbor.List{smithycbor.String("x")},
		}),
		smithycbor.Encode(smithycbor.List{smithycbor.String("not a map")}),
		// indefinite map {"__type": "T", "message": "M"}
		{0xbf, 0x66, '_', '_', 't', 'y', 'p', 'e', 0x61, 'T', 0x67, 'm', 'e', 's', 's', 'a', 'g', 'e', 0x61, 'M', 0xff},
		// indefinite string value
		{0xa1, 0x66, '_', '_', 't', 'y', 'p', 'e', 0x7f, 0x61, 'a', 0x61, 'b', 0xff},
		// reserved simple value inside a skipped item
		{0xa1, 0x61, 'a', 0xf8, 0x01},
		{0xa1, 0x61, 'a', 0xf0},
		// truncated float
		{0xa1, 0x61, 'a', 0xfb, 0, 0, 0},
		// duplicate key, last wins
		{0xa2, 0x67, 'm', 'e', 's', 's', 'a', 'g', 'e', 0x61, 'a', 0x67, 'm', 'e', 's', 's', 'a', 'g', 'e', 0x61, 'b'},
		// trailing bytes after the item are ignored
		{0xa0, 0xff, 0xff},
		// array and map lengths of 2^63 and 2^64-1
		{0xa1, 0x61, 'a', 0x9b, 0x80, 0, 0, 0, 0, 0, 0, 0},
		{0xa1, 0x61, 'a', 0xbb, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		{0xbb, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	}

	// 200 nested arrays, deeper than either implementation follows
	deep := bytes.Repeat([]byte{0x81}, 200)
	seeds = append(seeds, append([]byte{0xa1, 0x61, 'a'}, append(deep, 0x00)...))
	seeds = append(seeds, append(deep, 0x00))
	return seeds
}

func TestGetProtocolErrorInfo(t *testing.T) {
	for i, p := range errorInfoSeeds() {
		wantTyp, wantMsg, wantErr := errorInfoViaDecode(p)
		typ, msg, err := GetProtocolErrorInfo(p)

		// Decode reads a length above MaxInt as empty, which Scanner rejects.
		if errors.Is(err, errLengthOverflow) {
			continue
		}
		if (err != nil) != (wantErr != nil) {
			t.Errorf("%d: %x: err = %v, want %v", i, p, err, wantErr)
			continue
		}
		if typ != wantTyp || msg != wantMsg {
			t.Errorf("%d: %x: got (%q, %q), want (%q, %q)", i, p, typ, msg, wantTyp, wantMsg)
		}
	}
}

func FuzzGetProtocolErrorInfo(f *testing.F) {
	for _, p := range errorInfoSeeds() {
		f.Add(p)
	}

	f.Fuzz(func(t *testing.T, p []byte) {
		wantTyp, wantMsg, wantErr := errorInfoViaDecode(p)
		typ, msg, err := GetProtocolErrorInfo(p)

		if errors.Is(err, errLengthOverflow) {
			return
		}
		if (err != nil) != (wantErr != nil) {
			t.Fatalf("%x: err = %v, want %v", p, err, wantErr)
		}
		if typ != wantTyp || msg != wantMsg {
			t.Fatalf("%x: got (%q, %q), want (%q, %q)", p, typ, msg, wantTyp, wantMsg)
		}
	})
}

func TestScannerNext(t *testing.T) {
	// {"a": [1, -2, h'01', "s", true, null, undefined, 1.5, tag(1, 3)], "b": {}}
	p := smithycbor.Encode(smithycbor.Map{
		"a": smithycbor.List{
			smithycbor.Uint(1),
			smithycbor.NegInt(2),
			smithycbor.Slice{1},
			smithycbor.String("s"),
			smithycbor.Bool(true),
			&smithycbor.Nil{},
			&smithycbor.Undefined{},
			smithycbor.Float64(1.5),
			&smithycbor.Tag{ID: 1, Value: smithycbor.Uint(3)},
		},
	})

	want := []Token{
		{Kind: KindMap, Len: 1},
		{Kind: KindString, Bytes: []byte("a")},
		{Kind: KindArray, Len: 9},
		{Kind: KindUint, Uint: 1},
		{Kind: KindNegInt, Uint: 1},
		{Kind: KindBytes, Bytes: []byte{1}},
		{Kind: KindString, Bytes: []byte("s")},
		{Kind: KindBool, Bool: true},
		{Kind: KindNull},
		{Kind: KindUndefined},
		{Kind: KindFloat, Float: 1.5},
		{Kind: KindTag, Uint: 1},
		{Kind: KindUint, Uint: 3},
	}

	s := NewScanner(p)
	for i, w := range want {
		got, err := s.Next()
		if err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if got.Kind != w.Kind || got.Bool != w.Bool || got.Indefinite != w.Indefinite || got.Len != w.Len || got.Uint != w.Uint ||
			got.Float != w.Float || !bytes.Equal(got.Bytes, w.Bytes) {
			t.Errorf("%d: got %+v, want %+v", i, got, w)
		}
	}

	if _, err := s.Next(); err == nil {
		t.Error("expected an error at end of input")
	}
}

func TestScannerNextIndefinite(t *testing.T) {
	// [_ 1, (_ "a" "b")] as an indefinite array holding a uint and a chunked string
	s := NewScanner([]byte{0x9f, 0x01, 0x7f, 0x61, 'a', 0x61, 'b', 0xff, 0xff})

	kinds := []Kind{KindArray, KindUint, KindString, KindBreak}
	for i, k := range kinds {
		tok, err := s.Next()
		if err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		if tok.Kind != k {
			t.Fatalf("%d: got kind %d, want %d", i, tok.Kind, k)
		}
		if k == KindArray && !tok.Indefinite {
			t.Error("array is not indefinite")
		}
		if k == KindString && string(tok.Bytes) != "ab" {
			t.Errorf("string = %q, want %q", tok.Bytes, "ab")
		}
	}
}

func TestScannerNextErrors(t *testing.T) {
	for name, p := range map[string][]byte{
		"empty":            nil,
		"truncated uint":   {0x19, 0x01},
		"truncated string": {0x63, 'a'},
		"reserved simple":  {0xf0},
		"simple one byte":  {0xf8, 0x20},
		"reserved minor":   {0x1c},
		"truncated float":  {0xfb, 0, 0},
	} {
		if _, err := NewScanner(p).Next(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLengthOverflowsInt(t *testing.T) {
	for name, head := range map[string][]byte{
		"array 2^63":   {0x9b, 0x80, 0, 0, 0, 0, 0, 0, 0},
		"array 2^64-1": {0x9b, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
		"map 2^63":     {0xbb, 0x80, 0, 0, 0, 0, 0, 0, 0},
		"map 2^64-1":   {0xbb, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	} {
		// a trailing break and items would be consumed if the length wrapped
		// to -1, which ReadList and friends treat as indefinite
		p := append(append([]byte{}, head...), 0x01, 0x02, 0xff)

		t.Run(name+"/Next", func(t *testing.T) {
			if _, err := NewScanner(p).Next(); !errors.Is(err, errLengthOverflow) {
				t.Errorf("err = %v, want errLengthOverflow", err)
			}
		})
		t.Run(name+"/skip", func(t *testing.T) {
			if err := NewScanner(p).skip(); !errors.Is(err, errLengthOverflow) {
				t.Errorf("err = %v, want errLengthOverflow", err)
			}
		})
		t.Run(name+"/GetProtocolErrorInfo", func(t *testing.T) {
			_, _, err := GetProtocolErrorInfo(append([]byte{0xa1, 0x61, 'x'}, p...))
			if !errors.Is(err, errLengthOverflow) {
				t.Errorf("err = %v, want errLengthOverflow", err)
			}
		})
	}
}

func TestReadFloat64Lossless(t *testing.T) {
	const max = 1 << 53

	for name, c := range map[string]struct {
		in     []byte
		expect float64
		err    bool
	}{
		"uint 0":           {in: []byte{0x00}, expect: 0},
		"uint 2^53":        {in: []byte{0x1b, 0, 0x20, 0, 0, 0, 0, 0, 0}, expect: max},
		"uint 2^53+1":      {in: []byte{0x1b, 0, 0x20, 0, 0, 0, 0, 0, 1}, err: true},
		"uint 2^64-1":      {in: []byte{0x1b, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, err: true},
		"negint -1":        {in: []byte{0x20}, expect: -1},
		"negint -2^53":     {in: []byte{0x3b, 0, 0x1f, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, expect: -max},
		"negint -(2^53+1)": {in: []byte{0x3b, 0, 0x20, 0, 0, 0, 0, 0, 0}, err: true},
		"negint -2^64":     {in: []byte{0x3b, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, err: true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := NewScanner(c.in).readFloat64()
			if c.err {
				if err == nil {
					t.Fatalf("got %v, expected an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.expect {
				t.Errorf("got %v, want %v", got, c.expect)
			}
		})
	}
}
