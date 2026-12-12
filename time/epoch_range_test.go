package time

import (
	"testing"
	"time"
)

// Instants outside roughly 1678-2262 do not fit in int64 nanoseconds.
func TestEpochSecondsOutsideUnixNanoRange(t *testing.T) {
	for name, c := range map[string]struct {
		epoch float64
		want  time.Time
	}{
		"year 9999":        {253402300799, time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)},
		"year 2300 millis": {10413792000.125, time.Date(2300, 1, 1, 0, 0, 0, 125e6, time.UTC)},
		"year 1600":        {-11676096000, time.Date(1600, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ParseEpochSeconds(c.epoch); !got.Equal(c.want) {
				t.Errorf("ParseEpochSeconds(%v) = %v, want %v", c.epoch, got, c.want)
			}
			if got := FormatEpochSeconds(c.want); got != c.epoch {
				t.Errorf("FormatEpochSeconds(%v) = %v, want %v", c.want, got, c.epoch)
			}
		})
	}
}

// Sub-millisecond precision is truncated toward the epoch on both sides of it.
func TestFormatEpochSecondsTruncatesTowardEpoch(t *testing.T) {
	for in, want := range map[time.Time]float64{
		time.Unix(0, 1_500_000):    0.001,
		time.Unix(0, -1_500_000):   -0.001,
		time.Unix(-2, 999_999_999): -1,
	} {
		if got := FormatEpochSeconds(in); got != want {
			t.Errorf("FormatEpochSeconds(%v) = %v, want %v", in.UTC(), got, want)
		}
	}
}
