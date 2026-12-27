package protocol_test

import (
	"math/big"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	"github.com/aws/smithy-go/internal/cbor"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	"github.com/aws/smithy-go/transport/http/protocol/internal/json"
	"github.com/aws/smithy-go/transport/http/protocol/internal/query"
	"github.com/aws/smithy-go/transport/http/protocol/internal/xml"
)

const matrixN = 32

type matrixKind struct {
	name   string
	target *smithy.Schema
	write  func(s smithy.ShapeSerializer, m *smithy.Schema)
	read   func(d smithy.ShapeDeserializer, m *smithy.Schema) error
}

func scalar[T any](name string, target *smithy.Schema, v T,
	w func(smithy.ShapeSerializer, *smithy.Schema, T),
	r func(smithy.ShapeDeserializer, *smithy.Schema, *T) error) matrixKind {
	return matrixKind{name, target,
		func(s smithy.ShapeSerializer, m *smithy.Schema) { w(s, m, v) },
		func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var out T; return r(d, m, &out) },
	}
}

func matrixKinds() []matrixKind {
	str := func(n, v string) matrixKind {
		return scalar(n, prelude.String, v, smithy.ShapeSerializer.WriteString, smithy.ShapeDeserializer.ReadString)
	}
	ts := func(format string) matrixKind {
		t := smithy.NewSchema(id("TS"+format), smithy.ShapeTypeTimestamp, 0, &traits.TimestampFormat{Format: format})
		return scalar("time_"+format, t, time.Unix(1700000000, 123000000).UTC(), smithy.ShapeSerializer.WriteTime, smithy.ShapeDeserializer.ReadTime)
	}

	nested := smithy.NewSchema(id("Nested"), smithy.ShapeTypeStructure, 1)
	nName := nested.AddMember("Name", prelude.String)
	union := smithy.NewSchema(id("U"), smithy.ShapeTypeUnion, 1)
	uText := union.AddMember("Text", prelude.String)
	empty := smithy.NewSchema(id("Empty"), smithy.ShapeTypeStructure, 0)
	ints := smithy.NewSchema(id("Ints"), smithy.ShapeTypeList, 1)
	intm := ints.AddMember("member", prelude.Integer)
	intMap := smithy.NewSchema(id("IntMap"), smithy.ShapeTypeMap, 2)
	mk := intMap.AddMember("key", prelude.String)
	mv := intMap.AddMember("value", prelude.Integer)

	extraT := smithy.NewSchema(id("Extra"), smithy.ShapeTypeStructure, 2)
	wrap := smithy.NewSchema(id("Wrap"), smithy.ShapeTypeStructure, 3)
	extra := wrap.AddMember("Extra", extraT)
	exS := extraT.AddMember("S", prelude.String)
	exL := extraT.AddMember("L", ints)
	bi, _ := new(big.Int).SetString("123456789012345678901234567890", 10)

	return []matrixKind{
		scalar("bool", prelude.Boolean, true, smithy.ShapeSerializer.WriteBool, smithy.ShapeDeserializer.ReadBool),
		scalar("int8", prelude.Byte, int8(100), smithy.ShapeSerializer.WriteInt8, smithy.ShapeDeserializer.ReadInt8),
		scalar("int16", prelude.Short, int16(30000), smithy.ShapeSerializer.WriteInt16, smithy.ShapeDeserializer.ReadInt16),
		scalar("int32", prelude.Integer, int32(2000000000), smithy.ShapeSerializer.WriteInt32, smithy.ShapeDeserializer.ReadInt32),
		scalar("int64", prelude.Long, int64(9e18), smithy.ShapeSerializer.WriteInt64, smithy.ShapeDeserializer.ReadInt64),
		scalar("float32", prelude.Float, float32(3.14159), smithy.ShapeSerializer.WriteFloat32, smithy.ShapeDeserializer.ReadFloat32),
		scalar("float64", prelude.Double, 3.14159265358979, smithy.ShapeSerializer.WriteFloat64, smithy.ShapeDeserializer.ReadFloat64),
		str("string", "the quick brown fox jumps over"),
		str("string_escaped", "a\"b\\c\n<d>&'e\tf"),
		str("string_unicode", "héllo wörld — 日本語"),
		scalar("blob", prelude.Blob, []byte("0123456789012345678901234567890123456789"), smithy.ShapeSerializer.WriteBlob, smithy.ShapeDeserializer.ReadBlob),
		ts("epoch-seconds"), ts("date-time"), ts("http-date"),
		scalar("bigint", prelude.BigInteger, bi, smithy.ShapeSerializer.WriteBigInt, smithy.ShapeDeserializer.ReadBigInt),
		scalar("bigint_small", prelude.BigInteger, big.NewInt(123456789), smithy.ShapeSerializer.WriteBigInt, smithy.ShapeDeserializer.ReadBigInt),
		scalar("bigdecimal", prelude.BigDecimal, &smithy.BigDecimal{Mantissa: big.NewInt(1234567890), Exp: -4}, smithy.ShapeSerializer.WriteBigDecimal, smithy.ShapeDeserializer.ReadBigDecimal),
		{"unknown_member", nested,
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteStruct(m)
				s.WriteString(nName, "v")
				s.WriteStruct(extra)
				s.WriteString(exS, "ignored ignored")
				s.WriteList(exL)
				s.WriteInt32(intm, 1)
				s.WriteInt32(intm, 2)
				s.CloseList()
				s.CloseStruct()
				s.CloseStruct()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v string
				return smithy.ReadStruct(d, nested, func(f *smithy.Schema) error { return d.ReadString(f, &v) })
			}},
		{"struct", nested,
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteStruct(m)
				s.WriteString(nName, "v")
				s.CloseStruct()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v string
				return smithy.ReadStruct(d, nested, func(f *smithy.Schema) error { return d.ReadString(f, &v) })
			}},
		{"empty_struct", empty,
			func(s smithy.ShapeSerializer, m *smithy.Schema) { s.WriteStruct(m); s.CloseStruct() },
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				return smithy.ReadStruct(d, empty, func(f *smithy.Schema) error { return nil })
			}},
		{"union", union,
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteUnion(m, uText)
				s.WriteString(uText, "v")
				s.CloseUnion()
			},
			nil},
		{"list", ints,
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteList(m)
				s.WriteInt32(intm, 1)
				s.WriteInt32(intm, 2)
				s.CloseList()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v int32
				return smithy.ReadList(d, m, func() error { return d.ReadInt32(intm, &v) })
			}},
		{"map", intMap,
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteMap(m)
				s.WriteKey(mk, "alpha")
				s.WriteInt32(mv, 1)
				s.WriteKey(mk, "beta")
				s.WriteInt32(mv, 2)
				s.CloseMap()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v int32
				return smithy.ReadMap(d, m, func(string) error { return d.ReadInt32(mv, &v) })
			}},
		{"nil", prelude.String,
			func(s smithy.ShapeSerializer, m *smithy.Schema) { s.WriteNil(m) },
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { _, err := d.ReadNil(m); return err }},
	}
}

func matrixCase(k matrixKind) (root, list, member *smithy.Schema, ser func(smithy.ShapeSerializer)) {
	list = smithy.NewSchema(id("L"+k.name), smithy.ShapeTypeList, 1)
	member = list.AddMember("member", k.target)
	root = smithy.NewSchema(id("R"+k.name), smithy.ShapeTypeStructure, 1)
	v := root.AddMember("Values", list)
	ser = func(s smithy.ShapeSerializer) {
		s.WriteStruct(root)
		s.WriteList(v)
		for range matrixN {
			k.write(s, member)
		}
		s.CloseList()
		s.CloseStruct()
	}
	return
}

type codecSer interface {
	smithy.ShapeSerializer
	Bytes() []byte
}

var matrixSerializers = []struct {
	name string
	new  func() codecSer
}{
	{"json", func() codecSer { return json.NewShapeSerializer() }},
	{"cbor", func() codecSer { return cbor.NewShapeSerializer() }},
	{"xml", func() codecSer { return xml.NewShapeSerializer() }},
	{"query", func() codecSer { return query.NewShapeSerializer("Op", "1") }},
}

func closeCodec(v any) {
	if c, ok := v.(interface{ Close() }); ok {
		c.Close()
	}
}

func BenchmarkMatrixSerialize(b *testing.B) {
	for _, c := range matrixSerializers {
		for _, k := range matrixKinds() {
			b.Run(c.name+"/"+k.name, func(b *testing.B) {
				_, _, _, ser := matrixCase(k)
				b.ReportAllocs()
				for b.Loop() {
					s := c.new()
					ser(s)
					if len(s.Bytes()) == 0 {
						b.Fatal("empty")
					}
					closeCodec(s)
				}
			})
		}
	}
}

func BenchmarkMatrixDeserialize(b *testing.B) {
	decoders := map[string]func([]byte) smithy.ShapeDeserializer{
		"json": func(p []byte) smithy.ShapeDeserializer { return json.NewShapeDeserializer(p) },
		"cbor": func(p []byte) smithy.ShapeDeserializer { return cbor.NewShapeDeserializer(p) },
		"xml":  func(p []byte) smithy.ShapeDeserializer { return xml.NewShapeDeserializer(p) },
	}
	for _, c := range matrixSerializers[:3] {
		for _, k := range matrixKinds() {
			if k.read == nil {
				continue
			}
			b.Run(c.name+"/"+k.name, func(b *testing.B) {
				root, _, member, ser := matrixCase(k)
				s := c.new()
				ser(s)
				payload := append([]byte(nil), s.Bytes()...)
				one := func() error {
					d := decoders[c.name](payload)
					defer closeCodec(d)
					return smithy.ReadStruct(d, root, func(v *smithy.Schema) error {
						return smithy.ReadList(d, v, func() error { return k.read(d, member) })
					})
				}
				if err := one(); err != nil {
					b.Skip(err)
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := one(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

func BenchmarkDocument(b *testing.B) {
	var doc document.Value = document.Opaque{Value: map[string]any{
		"name": "resource", "count": 42, "ratio": 0.75, "on": true, "none": nil,
		"tags": []any{"a", "b", "c"}, "nested": map[string]any{"id": "x-1", "sizes": []any{1, 2, 3}},
	}}
	root := smithy.NewSchema(id("DocRoot"), smithy.ShapeTypeStructure, 1)
	m := root.AddMember("Doc", prelude.Document)
	s := json.NewShapeSerializer()
	s.WriteStruct(root)
	s.WriteDocument(m, doc)
	s.CloseStruct()
	payload := append([]byte(nil), s.Bytes()...)
	s.Close()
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
	b.Run("deserialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			d := json.NewShapeDeserializer(payload)
			var v document.Value
			err := smithy.ReadStruct(d, root, func(f *smithy.Schema) error { return d.ReadDocument(f, &v) })
			if err != nil || v == nil {
				b.Fatal(err)
			}
			d.Close()
		}
	})
}
