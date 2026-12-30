package query

import (
	"net/url"
	"strings"
	"testing"
)

func TestAppendQueryEscape(t *testing.T) {
	var all strings.Builder
	for c := 0; c < 256; c++ {
		all.WriteByte(byte(c))
	}
	cases := []string{
		"",
		" ",
		"%",
		"plain",
		"MetricData.member.12.Dimensions.member.1.Name",
		"2021-01-01T00:00:00Z",
		"/dev/xvda1",
		"a b+c&d=e",
		"trailing/",
		"/leading",
		"héllo wörld",
		all.String(),
	}
	for _, s := range cases {
		want := url.QueryEscape(s)
		if got := string(appendQueryEscape([]byte("x"), s)); got != "x"+want {
			t.Errorf("appendQueryEscape(%q) = %q, want %q", s, got, "x"+want)
		}
		if got := escapedLen(s); got != len(want) {
			t.Errorf("escapedLen(%q) = %d, want %d", s, got, len(want))
		}
	}
}

var escapeBenchInputs = []string{
	"MetricData.member.12.Dimensions.member.1.Name",
	"InstanceId",
	"MetricData.member.12.Timestamp",
	"2021-01-01T00:00:00Z",
	"MetricData.member.12.Dimensions.member.2.Value",
	"/dev/xvda1",
	"MetricData.member.12.Value",
	"1024",
}

func BenchmarkAppendQueryEscape(b *testing.B) {
	buf := make([]byte, 0, 1024)
	for b.Loop() {
		buf = buf[:0]
		for _, s := range escapeBenchInputs {
			buf = appendQueryEscape(buf, s)
		}
	}
}

func BenchmarkEscapedLen(b *testing.B) {
	var n int
	for b.Loop() {
		for _, s := range escapeBenchInputs {
			n += escapedLen(s)
		}
	}
	_ = n
}
