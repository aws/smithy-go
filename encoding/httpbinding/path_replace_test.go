package httpbinding

import (
	"bytes"
	"testing"
)

func TestPathReplace(t *testing.T) {
	cases := []struct {
		Orig, ExpPath, ExpRawPath []byte
		Key, Val                  string
		ExpectErr                 bool
	}{
		{
			Orig:       []byte("/{bucket}/{key+}"),
			ExpPath:    []byte("/123/{key+}"),
			ExpRawPath: []byte("/123/{key+}"),
			Key:        "bucket", Val: "123",
		},
		{
			Orig:       []byte("/{bucket}/{key+}"),
			ExpPath:    []byte("/{bucket}/abc"),
			ExpRawPath: []byte("/{bucket}/abc"),
			Key:        "key", Val: "abc",
		},
		{
			Orig:       []byte("/{bucket}/{key+}"),
			ExpPath:    []byte("/{bucket}/a/b/c"),
			ExpRawPath: []byte("/{bucket}/a/b/c"),
			Key:        "key", Val: "a/b/c",
		},
		{
			Orig:       []byte("/{bucket}/{key+}"),
			ExpPath:    []byte("/1/2/3/{key+}"),
			ExpRawPath: []byte("/1%2F2%2F3/{key+}"),
			Key:        "bucket", Val: "1/2/3",
		},
		{
			Orig:       []byte("/{bucket}/{key+}"),
			ExpPath:    []byte("/reallylongvaluegoesheregrowingarray/{key+}"),
			ExpRawPath: []byte("/reallylongvaluegoesheregrowingarray/{key+}"),
			Key:        "bucket", Val: "reallylongvaluegoesheregrowingarray",
		},
		{
			Orig:       []byte("/{namespace}/{name}"),
			ExpPath:    []byte("/{namespace}/value"),
			ExpRawPath: []byte("/{namespace}/value"),
			Key:        "name", Val: "value",
		},
		{
			Orig:       []byte("/{name}/{namespace}"),
			ExpPath:    []byte("/value/{namespace}"),
			ExpRawPath: []byte("/value/{namespace}"),
			Key:        "name", Val: "value",
		},
		{
			Orig: []byte("/{namespace}/{name+}"),
			Key:  "nam", Val: "value",
			ExpectErr: true,
		},
	}

	var buffer [64]byte

	for i, c := range cases {
		origRaw := make([]byte, len(c.Orig))
		copy(origRaw, c.Orig)

		path, _, err := replacePathElement(c.Orig, buffer[:0], c.Key, c.Val, false)
		if err != nil {
			if !c.ExpectErr {
				t.Fatalf("expected no error, got %v", err)
			}
		} else if c.ExpectErr {
			t.Fatalf("expect error, got none")
		}

		if c.ExpectErr {
			return
		}

		rawPath, _, err := replacePathElement(origRaw, buffer[:0], c.Key, c.Val, true)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if e, a := c.ExpPath, path; bytes.Compare(e, a) != 0 {
			t.Errorf("%d, expect uri path to be %q got %q", i, e, a)
		}
		if e, a := c.ExpRawPath, rawPath; bytes.Compare(e, a) != 0 {
			t.Errorf("%d, expect uri raw path to be %q got %q", i, e, a)
		}
	}
}

func TestEscapePath(t *testing.T) {
	for _, tt := range []struct {
		path, escaped, escapedWithSep string
	}{
		{"", "", ""},
		{"azAZ09-._~", "azAZ09-._~", "azAZ09-._~"},
		{"/a b/+%/", "/a%20b/%2B%25/", "%2Fa%20b%2F%2B%25%2F"},
		{"\x00\x0f\xffé", "%00%0F%FF%C3%A9", "%00%0F%FF%C3%A9"},
	} {
		if got := EscapePath(tt.path, false); got != tt.escaped {
			t.Errorf("EscapePath(%q, false) = %q, want %q", tt.path, got, tt.escaped)
		}
		if got := EscapePath(tt.path, true); got != tt.escapedWithSep {
			t.Errorf("EscapePath(%q, true) = %q, want %q", tt.path, got, tt.escapedWithSep)
		}
	}
}

func BenchmarkEscapePath(b *testing.B) {
	for _, tt := range []struct {
		name, path string
		encodeSep  bool
	}{
		{"unescaped", "reports/2026/summary-01.csv", false},
		{"separators", "reports/2026/summary-01.csv", true},
		{"mixed", "reports/Q1 results/東京 + 50%.csv", false},
	} {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				EscapePath(tt.path, tt.encodeSep)
			}
		})
	}
}
