package xml

import (
	"testing"

	"github.com/aws/smithy-go/internal/serde/pooltest"
)

type releasingDeserializer struct {
	*ShapeDeserializer
}

func (d releasingDeserializer) Close() { ReleaseShapeDeserializer(d.ShapeDeserializer) }

func TestDeserializerPool(t *testing.T) {
	pooltest.RunDeserializer(t,
		func() pooltest.Serializer { return NewShapeSerializer() },
		func(p []byte) pooltest.Deserializer { return releasingDeserializer{NewShapeDeserializer(p)} })
}

func TestReleasedDeserializerStartsClean(t *testing.T) {
	// leave the first deserializer mid-document, with an element open and a
	// token put back, so any state that survives release would show up
	d := NewShapeDeserializer([]byte(`<A x="1"><B>text</B>`))
	if _, err := d.token(); err != nil {
		t.Fatal(err)
	}
	if _, err := d.token(); err != nil {
		t.Fatal(err)
	}
	d.unread(tokStart)
	ReleaseShapeDeserializer(d)

	for i := 0; i < 4; i++ {
		d := NewShapeDeserializer([]byte(`<C><D>v</D></C>`))
		kind, err := d.token()
		if err != nil {
			t.Fatal(err)
		}
		if kind != tokStart || string(d.sc.local) != "C" || len(d.currAttrs) != 0 {
			t.Fatalf("got kind %v name %q attrs %v, want a fresh start at <C>", kind, d.sc.local, d.currAttrs)
		}
		if d.stack.Len() != 0 || d.sc.err != nil || len(d.sc.open) != 1 {
			t.Fatalf("state carried over from a released deserializer")
		}
		ReleaseShapeDeserializer(d)
	}
}

func BenchmarkNewReleaseShapeDeserializer(b *testing.B) {
	p := []byte(`<CopyObjectResult><ETag>"9bb58f26192e4ba00f01e2e7b136bbd8"</ETag><ChecksumType>SHA256</ChecksumType></CopyObjectResult>`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d := NewShapeDeserializer(p)
		for {
			if _, err := d.token(); err != nil {
				break
			}
		}
		ReleaseShapeDeserializer(d)
	}
}
