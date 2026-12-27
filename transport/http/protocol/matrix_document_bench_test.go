package protocol_test

import (
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	"github.com/aws/smithy-go/internal/cbor"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

func BenchmarkDocumentValue(b *testing.B) {
	var doc document.Value = document.Map{
		"name": document.String("resource"), "count": document.Number("42"), "on": document.Boolean(true),
		"none": document.Null{},
	}
	root := smithy.NewSchema(id("DocValueRoot"), smithy.ShapeTypeStructure, 1)
	m := root.AddMember("Doc", prelude.Document)
	b.Run("serialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s := json.NewShapeSerializer()
			s.WriteStruct(root)
			s.WriteDocument(m, doc)
			s.CloseStruct()
			s.Close()
		}
	})
}

func BenchmarkCBORUnion(b *testing.B) {
	uni := smithy.NewSchema(id("CUnion"), smithy.ShapeTypeUnion, 1)
	ut := uni.AddMember("Text", prelude.String)
	payload := []byte{0xa1, 0x64, 'T', 'e', 'x', 't', 0x61, 'v'}
	b.ReportAllocs()
	for b.Loop() {
		d := cbor.NewShapeDeserializer(payload)
		m, err := d.ReadUnion(uni)
		if err != nil || m != ut {
			b.Fatal(m, err)
		}
		var v string
		if err := d.ReadString(m, &v); err != nil {
			b.Fatal(err)
		}
		if _, err := d.ReadUnion(uni); err != nil {
			b.Fatal(err)
		}
		if c, ok := any(d).(interface{ Close() }); ok {
			c.Close() // pooled
		}
	}
}
