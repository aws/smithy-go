package xml

import (
	"bytes"
	"strings"
	"testing"
)

func TestEscapeString(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"x<&>\"'y", "x&lt;&amp;&gt;&#34;&#39;y"},
		{"a\x00\t\r\n\x1f z", "a\ufffd&#x9;&#xD;&#xA;\ufffd z"},
		{"café\u0085\u2028雪", "café&#x85;&#x2028;雪"},
		{"a\xff&\ufffdz", "a\ufffd&amp;\ufffdz"},
	} {
		var buf bytes.Buffer
		escapeString(&buf, tc.in)
		if got := buf.String(); got != tc.want {
			t.Errorf("escapeString(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func BenchmarkEscapeString(b *testing.B) {
	for _, tc := range []struct{ name, value string }{
		{"Element", "LastModified"},
		{"Text", strings.Repeat("object-key-1234/", 64)},
		{"Mixed", "café & tea <hot>"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			var buf bytes.Buffer
			for b.Loop() {
				buf.Reset()
				escapeString(&buf, tc.value)
			}
		})
	}
}
