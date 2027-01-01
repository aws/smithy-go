package cbor

import (
	"fmt"
	"testing"
)

func appendHead(p []byte, major majorType, n int) []byte {
	m := byte(major) << 5
	switch {
	case n < 24:
		return append(p, m|byte(n))
	case n < 256:
		return append(p, m|minorArg1, byte(n))
	default:
		return append(p, m|(minorArg1+1), byte(n>>8), byte(n))
	}
}

func appendText(p []byte, s string) []byte {
	return append(appendHead(p, majorTypeString, len(s)), s...)
}

// stringDoc encodes a map of n entries shaped like DynamoDB attribute values,
// {"attr_i": {"S": "..."}}, or {"attr_i": {"B": h'...'}} when binary is set.
func stringDoc(n int, binary bool) []byte {
	p := appendHead(nil, majorTypeMap, n)
	for i := 0; i < n; i++ {
		p = appendText(p, fmt.Sprintf("attr_%03d", i))
		p = appendHead(p, majorTypeMap, 1)
		v := fmt.Sprintf("value %d with a little text", i)
		if binary {
			p = appendText(p, "B")
			p = appendHead(p, majorTypeSlice, len(v))
			p = append(p, v...)
		} else {
			p = appendText(p, "S")
			p = appendText(p, v)
		}
	}
	return p
}

func walkDoc(d *ShapeDeserializer) error {
	switch d.sc.peekMajor() {
	case majorTypeString:
		var s string
		return d.ReadString(nil, &s)
	case majorTypeSlice:
		var b []byte
		return d.ReadBlob(nil, &b)
	case majorTypeMap:
		if err := d.ReadMap(nil); err != nil {
			return err
		}
		for {
			_, ok, err := d.ReadMapKey(nil)
			if err != nil || !ok {
				return err
			}
			if err := walkDoc(d); err != nil {
				return err
			}
		}
	default:
		return d.sc.skip()
	}
}

func TestReadString_ArenaBlocks(t *testing.T) {
	p := stringDoc(200, false)
	d := NewShapeDeserializer(p)
	defer d.Close()

	if err := d.ReadMap(nil); err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		k, ok, err := d.ReadMapKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		if err := d.ReadMap(nil); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.ReadMapKey(nil); err != nil {
			t.Fatal(err)
		}
		var v string
		if err := d.ReadString(nil, &v); err != nil {
			t.Fatal(err)
		}
		if _, _, err := d.ReadMapKey(nil); err != nil {
			t.Fatal(err)
		}
		got = append(got, k, v)
	}

	// the payload goes back to a pool and is reused, so nothing read may
	// alias it
	for i := range p {
		p[i] = 'X'
	}
	for i := 0; i < 200; i++ {
		wk, wv := fmt.Sprintf("attr_%03d", i), fmt.Sprintf("value %d with a little text", i)
		if got[2*i] != wk || got[2*i+1] != wv {
			t.Fatalf("[%d] got %q=%q, want %q=%q", i, got[2*i], got[2*i+1], wk, wv)
		}
	}
}

func benchmarkReadStrings(b *testing.B, n int, binary bool) {
	p := stringDoc(n, binary)
	b.ReportAllocs()
	b.SetBytes(int64(len(p)))
	for i := 0; i < b.N; i++ {
		d := NewShapeDeserializer(p)
		if err := walkDoc(d); err != nil {
			b.Fatal(err)
		}
		d.Close()
	}
}

func BenchmarkReadStrings_Text_20(b *testing.B)    { benchmarkReadStrings(b, 20, false) }
func BenchmarkReadStrings_Text_200(b *testing.B)   { benchmarkReadStrings(b, 200, false) }
func BenchmarkReadStrings_Binary_20(b *testing.B)  { benchmarkReadStrings(b, 20, true) }
func BenchmarkReadStrings_Binary_200(b *testing.B) { benchmarkReadStrings(b, 200, true) }
