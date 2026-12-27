package requestcompression

import (
	"bytes"
	"strconv"
	"testing"
)

func BenchmarkGzipCompress(b *testing.B) {
	for _, n := range []int{12 << 10, 256 << 10} {
		var in bytes.Buffer
		for i := 0; in.Len() < n; i++ {
			in.WriteString(`{"MetricName":"latency","Value":` + strconv.Itoa(i*7919%10007) + `}`)
		}
		b.Run(strconv.Itoa(n>>10)+"KB", func(b *testing.B) {
			r := bytes.NewReader(in.Bytes())
			b.ReportAllocs()
			for b.Loop() {
				r.Reset(in.Bytes())
				if _, err := gzipCompress(r); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
