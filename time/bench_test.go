package time

import "testing"

func BenchmarkParseEpochSeconds(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = ParseEpochSeconds(1772600767.123)
	}
}

func BenchmarkParseDateTime(b *testing.B) {
	for name, v := range map[string]string{
		"zulu":   "2026-03-04T05:06:07.123Z",
		"offset": "2026-03-04T05:06:07.123+01:00",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := ParseDateTime(v); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
