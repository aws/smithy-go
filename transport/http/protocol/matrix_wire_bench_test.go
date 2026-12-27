package protocol_test

import (
	"bytes"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/internal/cbor"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	"github.com/aws/smithy-go/transport/http/protocol/internal/xml"
)

// encodings that services may send and our serializers do not produce
func BenchmarkCBORWire(b *testing.B) {
	list := smithy.NewSchema(id("CL"), smithy.ShapeTypeList, 1)
	root := smithy.NewSchema(id("CR"), smithy.ShapeTypeStructure, 1)
	v := root.AddMember("V", list)
	for _, c := range []struct {
		name   string
		target *smithy.Schema
		item   string
		read   func(d smithy.ShapeDeserializer, m *smithy.Schema) error
	}{
		{"chunked_string", prelude.String, "\x7f\x65hello\x66 world\xff",
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var s string; return d.ReadString(m, &s) }},
		{"chunked_blob", prelude.Blob, "\x5f\x45hello\x46 world\xff",
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var s []byte; return d.ReadBlob(m, &s) }},
		{"float16", prelude.Float, "\xf9\x3e\x00",
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var s float32; return d.ReadFloat32(m, &s) }},
	} {
		member := list.AddMember("member", c.target)
		payload := []byte("\xbf\x61V\x9f")
		for range matrixN {
			payload = append(payload, c.item...)
		}
		payload = append(payload, 0xff, 0xff)
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				d := cbor.NewShapeDeserializer(payload)
				err := smithy.ReadStruct(d, root, func(*smithy.Schema) error {
					return smithy.ReadList(d, v, func() error { return c.read(d, member) })
				})
				if err != nil {
					b.Fatal(err)
				}
				closeCodec(d)
			}
		})
	}
}

func BenchmarkXMLTraits(b *testing.B) {
	ns := &traits.XMLNamespace{URI: "http://example.com/doc/", Prefix: "x"}
	flat := smithy.NewSchema(id("Flat"), smithy.ShapeTypeList, 1)
	fm := flat.AddMember("member", prelude.String)
	fmapS := smithy.NewSchema(id("FlatMap"), smithy.ShapeTypeMap, 2)
	fk := fmapS.AddMember("key", prelude.String)
	fv := fmapS.AddMember("value", prelude.String)
	item := smithy.NewSchema(id("AttrItem"), smithy.ShapeTypeStructure, 3, ns)
	aID := item.AddMember("Id", prelude.String, &traits.XMLAttribute{})
	aType := item.AddMember("Type", prelude.String, &traits.XMLAttribute{}, &traits.XMLName{Name: "xsi:type"})
	aName := item.AddMember("Name", prelude.String)
	root := smithy.NewSchema(id("XT"), smithy.ShapeTypeStructure, 3)
	rItem := root.AddMember("Item", item, ns)
	rList := root.AddMember("Flat", flat, &traits.XMLFlattened{})
	rMap := root.AddMember("Map", fmapS, &traits.XMLFlattened{})

	write := func(s smithy.ShapeSerializer) {
		s.WriteStruct(root)
		s.WriteStruct(rItem)
		s.WriteString(aID, "abc-123")
		s.WriteString(aType, "CanonicalUser")
		s.WriteString(aName, "name")
		s.CloseStruct()
		s.WriteList(rList)
		for range 8 {
			s.WriteString(fm, "value")
		}
		s.CloseList()
		s.WriteMap(rMap)
		for _, k := range []string{"a", "b", "c"} {
			s.WriteKey(fk, k)
			s.WriteString(fv, "value")
		}
		s.CloseMap()
		s.CloseStruct()
	}
	var payload []byte
	b.Run("serialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			s := xml.NewShapeSerializer()
			write(s)
			payload = s.Bytes()
			closeCodec(s)
		}
	})
	s := xml.NewShapeSerializer()
	write(s)
	payload = bytes.Clone(s.Bytes())
	b.Run("deserialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			d := xml.NewShapeDeserializer(payload)
			var v string
			err := smithy.ReadStruct(d, root, func(m *smithy.Schema) error {
				switch m {
				case rItem:
					return smithy.ReadStruct(d, item, func(f *smithy.Schema) error { return d.ReadString(f, &v) })
				case rList:
					return smithy.ReadList(d, m, func() error { return d.ReadString(fm, &v) })
				case rMap:
					return smithy.ReadMap(d, m, func(string) error { return d.ReadString(fv, &v) })
				}
				return nil
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}
