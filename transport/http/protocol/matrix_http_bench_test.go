package protocol_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	"github.com/aws/smithy-go/transport/http/protocol/restjson1"
)

type serFunc func(smithy.ShapeSerializer)

func (f serFunc) Serialize(s smithy.ShapeSerializer) { f(s) }

type deserFunc func(smithy.ShapeDeserializer) error

func (f deserFunc) Deserialize(d smithy.ShapeDeserializer) error { return f(d) }

// each binding of each scalar kind, alone on an otherwise empty operation
func BenchmarkBinding(b *testing.B) {
	p := restjson1.New(service)
	types := &smithy.TypeRegistry{}
	type place struct {
		name  string
		trait smithy.Trait
		uri   string
	}
	places := []place{
		{"header", &traits.HTTPHeader{Name: "x-amz-v"}, "/"},
		{"query", &traits.HTTPQuery{Name: "v"}, "/"},
		{"label", &traits.HTTPLabel{}, "/x/{V}"},
		{"status", &traits.HTTPResponseCode{}, "/"},
	}
	for _, pl := range places {
		for _, k := range matrixKinds() {
			list := strings.HasPrefix(k.name, "list")
			switch k.name {
			case "struct", "empty_struct", "union", "map", "nil", "unknown_member", "string_unicode":
				continue
			}
			if pl.name == "status" && k.name != "int32" {
				continue
			}
			in := smithy.NewSchema(id("In"+pl.name+k.name), smithy.ShapeTypeStructure, 1)
			target := k.target
			if list {
				continue
			}
			m := in.AddMember("V", target, pl.trait)
			op := smithy.NewOperationSchema(smithy.NewSchema(id("Op"), smithy.ShapeTypeOperation, 0,
				&traits.HTTP{Method: "GET", URI: pl.uri}), in, in)
			ser := serFunc(func(s smithy.ShapeSerializer) { s.WriteStruct(in); k.write(s, m); s.CloseStruct() })
			if pl.name != "status" {
				b.Run("serialize/"+pl.name+"/"+k.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						if err := p.SerializeRequest(context.Background(), op, ser, newRequest()); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
			if pl.name != "header" && pl.name != "status" {
				continue
			}
			// the wire text is whatever the serializer produces
			r := newRequest()
			if err := p.SerializeRequest(context.Background(), op, ser, r); err != nil {
				b.Fatal(err)
			}
			header := http.Header{"X-Amz-V": r.Header.Values("X-Amz-V")}
			if pl.name == "header" && len(header["X-Amz-V"]) == 0 {
				continue
			}
			de := deserFunc(func(d smithy.ShapeDeserializer) error {
				return smithy.ReadStruct(d, in, func(f *smithy.Schema) error { return k.read(d, f) })
			})
			b.Run("deserialize/"+pl.name+"/"+k.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := p.DeserializeResponse(context.Background(), op, types, response(200, header, nil), de); err != nil {
						b.Skip(err)
					}
				}
			})
		}
	}
}

func BenchmarkPayload(b *testing.B) {
	p := restjson1.New(service)
	types := &smithy.TypeRegistry{}
	inner := smithy.NewSchema(id("Inner"), smithy.ShapeTypeStructure, 1)
	iv := inner.AddMember("Name", prelude.String)
	uni := smithy.NewSchema(id("PUnion"), smithy.ShapeTypeUnion, 1)
	ut := uni.AddMember("Text", prelude.String)
	data := bytes.Repeat([]byte("x"), 4096)
	text := string(data)

	cases := []struct {
		name   string
		target *smithy.Schema
		body   []byte
		write  func(smithy.ShapeSerializer, *smithy.Schema)
		read   func(smithy.ShapeDeserializer, *smithy.Schema) error
	}{
		{"blob", prelude.Blob, data,
			func(s smithy.ShapeSerializer, m *smithy.Schema) { s.WriteBlob(m, data) },
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var v []byte; return d.ReadBlob(m, &v) }},
		{"string", prelude.String, data,
			func(s smithy.ShapeSerializer, m *smithy.Schema) { s.WriteString(m, text) },
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error { var v string; return d.ReadString(m, &v) }},
		{"struct", inner, []byte(`{"Name":"v"}`),
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteStruct(m)
				s.WriteString(iv, "v")
				s.CloseStruct()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				var v string
				return smithy.ReadStruct(d, inner, func(f *smithy.Schema) error { return d.ReadString(f, &v) })
			}},
		{"union", uni, []byte(`{"Text":"v"}`),
			func(s smithy.ShapeSerializer, m *smithy.Schema) {
				s.WriteUnion(m, ut)
				s.WriteString(ut, "v")
				s.CloseUnion()
			},
			func(d smithy.ShapeDeserializer, m *smithy.Schema) error {
				v, err := d.ReadUnion(uni)
				if err != nil || v == nil {
					return err
				}
				var s string
				if err := d.ReadString(v, &s); err != nil {
					return err
				}
				_, err = d.ReadUnion(uni)
				return err
			}},
	}
	for _, c := range cases {
		in := smithy.NewSchema(id("Payload"+c.name), smithy.ShapeTypeStructure, 1)
		m := in.AddMember("Body", c.target, &traits.HTTPPayload{})
		op := smithy.NewOperationSchema(smithy.NewSchema(id("Op"), smithy.ShapeTypeOperation, 0,
			&traits.HTTP{Method: "PUT", URI: "/"}), in, in)
		ser := serFunc(func(s smithy.ShapeSerializer) { s.WriteStruct(in); c.write(s, m); s.CloseStruct() })
		b.Run("serialize/"+c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r := newRequest()
				if err := p.SerializeRequest(context.Background(), op, ser, r); err != nil {
					b.Fatal(err)
				}
				if s := r.GetStream(); s != nil {
					io.Copy(io.Discard, s)
				}
			}
		})
		b.Run("deserialize/"+c.name, func(b *testing.B) {
			de := deserFunc(func(d smithy.ShapeDeserializer) error {
				return smithy.ReadStruct(d, in, func(f *smithy.Schema) error { return c.read(d, f) })
			})
			b.ReportAllocs()
			for b.Loop() {
				if err := p.DeserializeResponse(context.Background(), op, types, response(200, http.Header{}, c.body), de); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
