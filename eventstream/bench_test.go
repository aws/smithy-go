package eventstream

import (
	"bytes"
	"strconv"
	"testing"
)

func benchMessage(size int) Message {
	var m Message
	m.Headers.Set(EventTypeHeader, StringValue("chunk"))
	m.Headers.Set(MessageTypeHeader, StringValue(EventMessageType))
	m.Headers.Set(ContentTypeHeader, StringValue("application/json"))
	m.Payload = bytes.Repeat([]byte{'a'}, size)
	return m
}

func BenchmarkEncodeMessage(b *testing.B) {
	for _, size := range []int{128, 32 * 1024} {
		b.Run("payload="+strconv.Itoa(size), func(b *testing.B) {
			m := benchMessage(size)
			var w bytes.Buffer
			e := NewEncoder()
			b.ReportAllocs()
			for b.Loop() {
				w.Reset()
				if err := e.Encode(&w, m); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkDecodeMessage(b *testing.B) {
	for _, size := range []int{128, 32 * 1024} {
		for _, reuse := range []bool{false, true} {
			b.Run("payload="+strconv.Itoa(size)+"/reuseBuf="+strconv.FormatBool(reuse), func(b *testing.B) {
				var w bytes.Buffer
				if err := NewEncoder().Encode(&w, benchMessage(size)); err != nil {
					b.Fatal(err)
				}
				raw := w.Bytes()
				var buf []byte
				if reuse {
					buf = make([]byte, 64*1024)
				}
				d := NewDecoder()
				r := bytes.NewReader(raw)
				b.ReportAllocs()
				for b.Loop() {
					r.Reset(raw)
					if _, err := d.Decode(r, buf); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
