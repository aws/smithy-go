package httpbinding

import "testing"

var benchPath string

func BenchmarkEscapePathInput(b *testing.B) {
	for _, tc := range []struct{ name, path string }{
		{"clean", "reports/2026/summary-01.csv"},
		{"escaped", "reports/Q1 results/summary (final) + 50%.csv"},
		{"long", "reports/2026/holiday snaps/reports/2026/holiday snaps/reports/2026/holiday snaps/reports/2026/holiday snaps/reports/2026/holiday snaps/x"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				benchPath = EscapePath(tc.path, false)
			}
		})
		// what building a request does with a path label
		b.Run("label/"+tc.name, func(b *testing.B) {
			path, buf := make([]byte, 0, 512), make([]byte, 0, 512)
			b.ReportAllocs()
			for b.Loop() {
				path = append(path[:0], "/bucket/{Key+}"...)
				path, buf, _ = replacePathElement(path, buf, "Key", tc.path, true)
			}
		})
	}
}
