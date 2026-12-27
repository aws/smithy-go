package http

import "testing"

var benchValues []string

func BenchmarkSplitList(b *testing.B) {
	for _, tc := range []struct {
		name  string
		split func([]string) ([]string, error)
		vs    []string
	}{
		{"single", SplitHeaderListValues, []string{"one"}},
		{"repeated", SplitHeaderListValues, []string{"one", "two", "three", "four", "five", "six", "seven", "eight"}},
		{"combined", SplitHeaderListValues, []string{"one, two, three, four, five, six, seven, eight"}},
		{"quoted", SplitHeaderListValues, []string{`"one,two", three`, `four, "five,six"`}},
		{"dates", SplitHTTPDateTimestampHeaderListValues, []string{"Mon, 16 Dec 2019 23:48:18 GMT, Tue, 17 Dec 2019 23:48:18 GMT, Wed, 18 Dec 2019 23:48:18 GMT"}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				v, err := tc.split(tc.vs)
				if err != nil {
					b.Fatal(err)
				}
				benchValues = v
			}
		})
	}
}
