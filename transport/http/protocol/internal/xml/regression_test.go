package xml

import (
	"fmt"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
)

func TestMapEntryChildren(t *testing.T) {
	m := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "M"}, smithy.ShapeTypeMap, 2)
	m.AddMember("key", prelude.String)
	m.AddMember("value", prelude.String)
	o := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "O"}, smithy.ShapeTypeStructure, 3)
	o.AddMember("map", m)
	o.AddMember("flat", m, &traits.XMLFlattened{})
	o.AddMember("s", prelude.String)

	for name, c := range map[string]struct{ entry, want string }{
		"in order":           {`<key>k</key><value>v</value>`, "k=v "},
		"extra after value":  {`<key>k</key><value>v</value><x><y/></x>`, "k=v "},
		"value first":        {`<value>v</value><key>k</key>`, "k=v "},
		"self-closing value": {`<value/><x/><key>k</key>`, "k= "},
		"empty key":          {`<key/><value>v</value>`, "=v "},
	} {
		for shape, body := range map[string]string{
			"wrapped":   `<R><map><entry>` + c.entry + `</entry><entry><key>z</key><value>w</value></entry></map><s>after</s></R>`,
			"flattened": `<R><flat>` + c.entry + `</flat><flat><key>z</key><value>w</value></flat><s>after</s></R>`,
		} {
			t.Run(shape+" "+name, func(t *testing.T) {
				d := NewShapeDeserializer([]byte(body))
				var got, after string
				err := smithy.ReadStruct(d, o, func(ms *smithy.Schema) error {
					if ms.MemberName() == "s" {
						return d.ReadString(ms, &after)
					}
					return smithy.ReadMap(d, ms, func(k string) error {
						var v string
						err := d.ReadString(ms.MapValue(), &v)
						got += fmt.Sprintf("%s=%s ", k, v)
						return err
					})
				})
				if err != nil {
					t.Fatal(err)
				}
				if want := c.want + "z=w "; got != want || after != "after" {
					t.Errorf("got %q and %q, want %q and %q", got, after, want, "after")
				}
			})
		}
	}
}

// An entry without both a key and a value is an invalid response.
func TestMapEntryMissingChild(t *testing.T) {
	m := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "M"}, smithy.ShapeTypeMap, 2)
	m.AddMember("key", prelude.String)
	m.AddMember("value", prelude.String)
	o := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "O"}, smithy.ShapeTypeStructure, 2)
	o.AddMember("map", m)
	o.AddMember("flat", m, &traits.XMLFlattened{})

	const noKey, noValue, neither = `map entry is missing its "key" element`,
		`map entry is missing its "value" element`,
		`map entry is missing its "key" and "value" elements`
	for entry, want := range map[string]string{
		`<key>k</key>`:        noValue,
		`<key>k</key><x/>`:    noValue,
		`<value>v</value>`:    noKey,
		`<value/><x>y</x>`:    noKey,
		``:                    neither,
		`<x><key>k</key></x>`: neither,
	} {
		for _, body := range []string{
			`<R><map><entry>` + entry + `</entry><entry><key>z</key><value>w</value></entry></map></R>`,
			`<R><map><entry><key>z</key><value>w</value></entry><entry>` + entry + `</entry></map></R>`,
			`<R><flat>` + entry + `</flat></R>`,
		} {
			d := NewShapeDeserializer([]byte(body))
			err := smithy.ReadStruct(d, o, func(ms *smithy.Schema) error {
				return smithy.ReadMap(d, ms, func(string) error {
					var v string
					return d.ReadString(ms.MapValue(), &v)
				})
			})
			if err == nil || err.Error() != want {
				t.Errorf("%s: got %v, want %s", body, err, want)
			}
		}
	}
}

func TestMemberNameCollision(t *testing.T) {
	o := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "C"}, smithy.ShapeTypeStructure, 4)
	o.AddMember("attr", prelude.String, &traits.XMLAttribute{}, &traits.XMLName{Name: "id"})
	o.AddMember("elem", prelude.String, &traits.XMLName{Name: "id"})
	o.AddMember("Foo", prelude.String)
	o.AddMember("foo", prelude.String)

	d := NewShapeDeserializer([]byte(`<C id="A"><id>E</id><Foo>upper</Foo><foo>lower</foo></C>`))
	got := map[string]string{}
	err := smithy.ReadStruct(d, o, func(ms *smithy.Schema) error {
		var v string
		err := d.ReadString(ms, &v)
		got[ms.MemberName()] = v
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"attr": "A", "elem": "E", "Foo": "upper", "foo": "lower"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestAtElementValidatesElement(t *testing.T) {
	r := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "R"}, smithy.ShapeTypeStructure, 0)

	for body, ok := range map[string]bool{
		`<a><R><x/></R></a>`:    true,
		`<a><R/></a>`:           true,
		`<R></R>trailing <`:     true,
		`<R><x>`:                false,
		`<R><x></y></R>`:        false,
		`<R><x>&bad;</x></R>`:   false,
		`<a><R><x></x></a></R>`: false,
	} {
		d, err := NewShapeDeserializerAtElement([]byte(body), "R")
		if err != nil {
			t.Fatal(err)
		}

		err = smithy.ReadStruct(d, r, func(*smithy.Schema) error { return nil })
		if (err == nil) != ok {
			t.Errorf("%q: err=%v", body, err)
		}
	}
}

// Reading a value that comes before its key rewinds the scanner, which has to
// restore the open elements even when they outgrow its initial buffer.
func TestMapValueBeforeKeyDeeplyNested(t *testing.T) {
	tree := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "T"}, smithy.ShapeTypeStructure, 1)
	m := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "M"}, smithy.ShapeTypeMap, 2)
	m.AddMember("key", prelude.String)
	m.AddMember("value", tree)
	tree.AddMember("kids", m)

	const depth = 40
	body := ""
	for range depth {
		body = "<kids><entry><value>" + body + "</value><key>k</key></entry></kids>"
	}

	d := NewShapeDeserializer([]byte("<R>" + body + "</R>"))
	var got int
	var read func() error
	read = func() error {
		return smithy.ReadStruct(d, tree, func(ms *smithy.Schema) error {
			return smithy.ReadMap(d, ms, func(string) error {
				got++
				return read()
			})
		})
	}
	if err := read(); err != nil {
		t.Fatal(err)
	}
	if got != depth {
		t.Errorf("read %d entries, want %d", got, depth)
	}
}

// TestMemberNameCollision has the attribute member sort first; this is the
// other order.
func TestAttributeSortsAfterElement(t *testing.T) {
	o := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "O"}, smithy.ShapeTypeStructure, 2)
	o.AddMember("a", prelude.String, &traits.XMLName{Name: "id"})
	o.AddMember("z", prelude.String, &traits.XMLAttribute{}, &traits.XMLName{Name: "id"})

	d := NewShapeDeserializer([]byte(`<O id="A"><id>E</id></O>`))
	got := map[string]string{}
	err := smithy.ReadStruct(d, o, func(ms *smithy.Schema) error {
		var v string
		err := d.ReadString(ms, &v)
		got[ms.MemberName()] = v
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"a": "E", "z": "A"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestSplitCharacterData(t *testing.T) {
	o := smithy.NewSchema(smithy.ShapeID{Namespace: "t", Name: "O"}, smithy.ShapeTypeStructure, 1)
	o.AddMember("s", prelude.String)

	for _, body := range []string{"a<!--c-->b", "a<?p?>b", "a<![CDATA[b]]>", "<![CDATA[a]]>b"} {
		d := NewShapeDeserializer([]byte("<O><s>" + body + "</s></O>"))
		var got string
		err := smithy.ReadStruct(d, o, func(ms *smithy.Schema) error {
			return d.ReadString(ms, &got)
		})
		if err != nil || got != "ab" {
			t.Errorf("%q: got %q, err=%v", body, got, err)
		}
	}
}
