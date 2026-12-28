package json

import (
	"reflect"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
)

// The @jsonName of each member is the name of another, so a lookup by member
// name picks the wrong one.
func TestReadJSONNameOverMemberName(t *testing.T) {
	id := func(n string) smithy.ShapeID { return smithy.ShapeID{Namespace: "test", Name: n} }
	newShape := func(n string, st smithy.ShapeType) (*smithy.Schema, *smithy.Schema, *smithy.Schema) {
		s := smithy.NewSchema(id(n), st, 3)
		a := s.AddMember("a", prelude.Integer, &traits.JSONName{Name: "b"})
		b := s.AddMember("b", prelude.Integer, &traits.JSONName{Name: "c"})
		s.AddMember("d", prelude.Integer, &traits.JSONName{Name: "é"})
		return s, a, b
	}

	structSchema, _, _ := newShape("Struct", smithy.ShapeTypeStructure)
	unionSchema, ua, ub := newShape("Union", smithy.ShapeTypeUnion)

	newDeser := func(payload string) *ShapeDeserializer {
		return NewShapeDeserializer([]byte(payload), func(o *Options) { o.UseJSONName = true })
	}

	const payload = `{"b":1,"c":2,"\u00e9":3,"unknown":4}`
	wantStruct := []string{"a", "b", "d"}

	t.Run("struct", func(t *testing.T) {
		d := newDeser(payload)
		defer d.Close()

		var got []string
		err := smithy.ReadStruct(d, structSchema, func(m *smithy.Schema) error {
			got = append(got, m.MemberName())
			var v int32
			return d.ReadInt32(m, &v)
		})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, wantStruct) {
			t.Errorf("got members %v, want %v", got, wantStruct)
		}
	})

	t.Run("direct struct", func(t *testing.T) {
		d := newDeser(payload)
		defer d.Close()

		var got []string
		err := d.DirectReadStruct(structSchema, func(m *smithy.Schema) error {
			got = append(got, m.MemberName())
			var v int32
			return d.ReadInt32(m, &v)
		})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, wantStruct) {
			t.Errorf("got members %v, want %v", got, wantStruct)
		}
	})

	for _, tt := range []struct {
		payload string
		want    *smithy.Schema
	}{{`{"b":1}`, ua}, {`{"c":1}`, ub}} {
		t.Run("union "+tt.payload, func(t *testing.T) {
			d := newDeser(tt.payload)
			defer d.Close()

			got, err := d.ReadUnion(unionSchema)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got member %v, want %v", got.MemberName(), tt.want.MemberName())
			}
		})

		t.Run("direct union "+tt.payload, func(t *testing.T) {
			d := newDeser(tt.payload)
			defer d.Close()

			var got *smithy.Schema
			err := d.DirectReadUnion(unionSchema, func(m *smithy.Schema) error {
				got = m
				var v int32
				return d.ReadInt32(m, &v)
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got member %v, want %v", got, tt.want)
			}
		})
	}
}

// The same wire keys name different members of the outer and inner shapes, so
// each object must be looked up in its own shape, including after returning
// from a nested one.
func TestReadJSONNameNested(t *testing.T) {
	id := func(n string) smithy.ShapeID { return smithy.ShapeID{Namespace: "test", Name: n} }

	inner := smithy.NewSchema(id("Inner"), smithy.ShapeTypeStructure, 2)
	inner.AddMember("innerValue", prelude.Integer, &traits.JSONName{Name: "v"})
	inner.AddMember("innerOther", prelude.Integer, &traits.JSONName{Name: "w"})

	outer := smithy.NewSchema(id("Outer"), smithy.ShapeTypeStructure, 3)
	outer.AddMember("outerValue", prelude.Integer, &traits.JSONName{Name: "v"})
	nested := outer.AddMember("nested", inner, &traits.JSONName{Name: "n"})
	outer.AddMember("outerOther", prelude.Integer, &traits.JSONName{Name: "w"})

	const payload = `{"v":1,"n":{"v":2,"w":3},"w":4}`
	want := []string{"outerValue", "nested", "innerValue", "innerOther", "outerOther"}

	// repeated, so that later passes use a pooled deserializer
	for range 3 {
		d := NewShapeDeserializer([]byte(payload), func(o *Options) { o.UseJSONName = true })

		var got []string
		var read func(*smithy.Schema) error
		read = func(m *smithy.Schema) error {
			got = append(got, m.MemberName())
			if m == nested {
				return smithy.ReadStruct(d, m, read)
			}
			var v int32
			return d.ReadInt32(m, &v)
		}
		if err := smithy.ReadStruct(d, outer, read); err != nil {
			t.Fatal(err)
		}
		d.Close()

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got members %v, want %v", got, want)
		}
	}
}
