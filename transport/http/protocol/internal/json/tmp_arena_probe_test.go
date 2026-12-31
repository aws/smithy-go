package json

import (
	"bytes"
	"fmt"
	"testing"
	"unsafe"
)

func TestReadString_SmallPayloadArena(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteByte('[')
	var want []string
	for i := 0; i < 60; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		s := fmt.Sprintf("value-%02d", i)
		want = append(want, s)
		fmt.Fprintf(&buf, "%q", s)
	}
	buf.WriteByte(']')
	payload := buf.Bytes()
	if n := len(payload); n < 512 || n >= 2048 {
		t.Fatalf("payload is %d bytes, want 512-2047", n)
	}

	d := NewShapeDeserializer(payload)
	if err := d.ReadList(nil); err != nil {
		t.Fatal(err)
	}
	var got []string
	for {
		ok, err := d.ReadListItem(nil)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		var v string
		if err := d.ReadString(nil, &v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	d.Close()

	// the block is len(payload)/4 bytes, enough for the first 20 values
	for i := 1; i < 20; i++ {
		prev := uintptr(unsafe.Pointer(unsafe.StringData(got[i-1])))
		cur := uintptr(unsafe.Pointer(unsafe.StringData(got[i])))
		if cur-prev != uintptr(len(got[i-1])) {
			t.Fatalf("string %d not adjacent to string %d in one block", i, i-1)
		}
	}

	for i := range payload {
		payload[i] = 'X'
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("[%d] = %q after payload reuse, want %q", i, got[i], want[i])
		}
	}
}
