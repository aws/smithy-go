package protocol_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	"github.com/aws/smithy-go/transport/http/protocol/restjson1"
)

// list and map bindings, and @mediaType strings
func BenchmarkCollectionBinding(b *testing.B) {
	p := restjson1.New(service)
	types := &smithy.TypeRegistry{}
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}

	list := smithy.NewSchema(id("CBList"), smithy.ShapeTypeList, 1)
	lm := list.AddMember("member", prelude.String)
	mp := smithy.NewSchema(id("CBMap"), smithy.ShapeTypeMap, 2)
	mk := mp.AddMember("key", prelude.String)
	mv := mp.AddMember("value", prelude.String)
	media := smithy.NewSchema(id("CBMedia"), smithy.ShapeTypeString, 0, &traits.MediaType{Type: "application/json"})

	writeList := func(s smithy.ShapeSerializer, m *smithy.Schema) {
		s.WriteList(m)
		for _, w := range words {
			s.WriteString(lm, w)
		}
		s.CloseList()
	}
	writeMap := func(s smithy.ShapeSerializer, m *smithy.Schema) {
		s.WriteMap(m)
		for _, w := range words {
			s.WriteKey(mk, w)
			s.WriteString(mv, w)
		}
		s.CloseMap()
	}

	for _, c := range []struct {
		name   string
		target *smithy.Schema
		trait  smithy.Trait
		write  func(smithy.ShapeSerializer, *smithy.Schema)
		header http.Header
		read   func(smithy.ShapeDeserializer, *smithy.Schema) error
	}{
		{"header_list", list, &traits.HTTPHeader{Name: "x-v"}, writeList,
			http.Header{"X-V": {"alpha, bravo, charlie, delta, echo, foxtrot, golf, hotel"}},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v []string
				return smithy.ReadList(d, m, func() error {
					var s string
					err := d.ReadString(lm, &s)
					v = append(v, s)
					return err
				})
			}},
		{"query_list", list, &traits.HTTPQuery{Name: "v"}, writeList, nil, nil},
		{"query_params", mp, &traits.HTTPQueryParams{}, writeMap, nil, nil},
		{"prefix_headers", mp, &traits.HTTPPrefixHeaders{Prefix: "x-amz-meta-"}, writeMap,
			func() http.Header {
				h := http.Header{"Content-Type": {"a"}, "Date": {"b"}, "Server": {"c"}}
				for _, w := range words {
					h.Set("x-amz-meta-"+w, w)
				}
				return h
			}(),
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				v := map[string]string{}
				return smithy.ReadMap(d, m, func(k string) error {
					var s string
					err := d.ReadString(mv, &s)
					v[k] = s
					return err
				})
			}},
		{"media_type", media, &traits.HTTPHeader{Name: "x-v"},
			func(s smithy.ShapeSerializer, m *smithy.Schema) { s.WriteString(m, `{"a":"b"}`) },
			http.Header{"X-V": {"eyJhIjoiYiJ9"}},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var s string; return d.ReadString(m, &s) }},
	} {
		in := smithy.NewSchema(id("In"+c.name), smithy.ShapeTypeStructure, 1)
		m := in.AddMember("V", c.target, c.trait)
		op := smithy.NewOperationSchema(smithy.NewSchema(id("Op"), smithy.ShapeTypeOperation, 0,
			&traits.HTTP{Method: "GET", URI: "/"}), in, in)
		ser := serFunc(func(s smithy.ShapeSerializer) { s.WriteStruct(in); c.write(s, m); s.CloseStruct() })
		b.Run("serialize/"+c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := p.SerializeRequest(context.Background(), op, ser, newRequest()); err != nil {
					b.Fatal(err)
				}
			}
		})
		if c.read == nil {
			continue
		}
		de := deserFunc(func(d smithy.ShapeDeserializer) error {
			return smithy.ReadStruct(d, in, func(f *smithy.Schema) error { return c.read(d, f) })
		})
		b.Run("deserialize/"+c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := p.DeserializeResponse(context.Background(), op, types, response(200, c.header, nil), de); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
