package http

import (
	"bytes"
	"testing"
)

func BenchmarkComputeMD5Checksum(b *testing.B) {
	p := bytes.Repeat([]byte("a"), 4096)
	r := bytes.NewReader(p)
	b.ReportAllocs()
	for b.Loop() {
		r.Reset(p)
		if _, err := computeMD5Checksum(r); err != nil {
			b.Fatal(err)
		}
	}
}
