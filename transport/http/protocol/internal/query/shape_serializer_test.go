package query

import (
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
)

func TestSerializeDenseMapNilValue(t *testing.T) {
	cases := map[string]struct {
		value *smithy.Schema
		write func(*ShapeSerializer, *smithy.Schema)
	}{
		"blob": {
			value: prelude.Blob,
			write: func(s *ShapeSerializer, v *smithy.Schema) { s.WriteBlob(v, nil) },
		},
		"bigInteger": {
			value: prelude.BigInteger,
			write: func(s *ShapeSerializer, v *smithy.Schema) { s.WriteBigInt(v, nil) },
		},
		"bigDecimal": {
			value: prelude.BigDecimal,
			write: func(s *ShapeSerializer, v *smithy.Schema) { s.WriteBigDecimal(v, nil) },
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			m := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Map"}, smithy.ShapeTypeMap, 2)
			m.AddMember("key", prelude.String)
			m.AddMember("value", c.value)
			input := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Input"}, smithy.ShapeTypeStructure, 2)
			attrs := input.AddMember("Attrs", m)
			after := input.AddMember("After", prelude.String)

			s := NewShapeSerializer("Op", "2026-01-01")
			defer s.Close()
			s.WriteStruct(input)
			s.WriteMap(attrs)
			s.WriteKey(m.MapKey(), "b")
			s.WriteString(m.MapValue(), "1")
			s.WriteKey(m.MapKey(), "a")
			c.write(s, m.MapValue())
			s.CloseMap()
			s.WriteString(after, "z")
			s.CloseStruct()

			expect := "Action=Op&After=z&Attrs.entry.1.key=a&Attrs.entry.2.key=b&Attrs.entry.2.value=1&Version=2026-01-01"
			if actual := string(s.Bytes()); actual != expect {
				t.Errorf("expect %s, got %s", expect, actual)
			}
		})
	}
}
