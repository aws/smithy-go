package json

import (
	"math/big"
	"testing"
)

// shaped like a DynamoDB item, which the SDK writes with this encoder
func BenchmarkEncoder(b *testing.B) {
	long := "a string value that is longer than thirty two bytes, with \"quotes\""
	blob := make([]byte, 64)
	b.ReportAllocs()
	for b.Loop() {
		e := NewEncoder()
		o := e.Object()
		for _, k := range []string{"id", "name", "description"} {
			m := o.Key(k).Object()
			m.Key("S").String(long)
			m.Close()
		}
		o.Key("n").Long(1234567)
		o.Key("d").Double(3.25)
		o.Key("ok").Boolean(true)
		o.Key("blob").Base64EncodeBytes(blob)
		o.Key("big").BigInteger(big.NewInt(123456789))
		o.Key("nil").Null()
		a := o.Key("list").Array()
		for range 8 {
			a.Value().String("item")
		}
		a.Close()
		o.Close()
		if len(e.Bytes()) == 0 {
			b.Fatal("empty")
		}
	}
}
