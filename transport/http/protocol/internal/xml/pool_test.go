package xml

import (
	"sync"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/internal/serde/pooltest"
	"github.com/aws/smithy-go/prelude"
)

var pooltestSchema = func() *smithy.Schema {
	s := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Shape"}, smithy.ShapeTypeStructure, 1)
	s.AddMember("id", prelude.String)
	return s
}()

func TestSerializerPool(t *testing.T) {
	pooltest.RunSerializer(t, func() pooltest.Serializer { return NewShapeSerializer() })
}

// released is a deserializer that the shared checks can Close.
type released struct{ *ShapeDeserializer }

func (r released) Close() { Release(r.ShapeDeserializer) }

func TestDeserializerPool(t *testing.T) {
	pooltest.RunDeserializer(t,
		func() pooltest.Serializer { return NewShapeSerializer() },
		func(p []byte) pooltest.Deserializer { return released{NewShapeDeserializer(p)} })
}

// A deserializer that is closed part way through a document, or after failing
// on one, must leave nothing behind for the next document.
func TestDeserializerPoolAfterAbandonedDocument(t *testing.T) {
	abandoned := []string{
		``,
		`<Shape><id>abc`,
		`<Shape><id>abc</nope></Shape>`,
		`<Shape attr="1"><tags/><id>x</id></Shape>`,
		`<Shape><a><b><c><d><e><f><g><h><i><j><k><l><m><n><o><p><q><r>`,
		`<Shape><id>a &amp; b &#x41;</id><data>!!!</data></Shape>`,
	}

	// read part of the document, then drop it
	abandon := func(doc string) {
		d := NewShapeDeserializer([]byte(doc))
		defer Release(d)

		if err := d.ReadStruct(pooltestSchema); err != nil {
			return
		}
		if _, err := d.ReadStructMember(); err != nil {
			return
		}
		var s string
		d.ReadString(nil, &s)
	}

	want := pooltest.MakeInput(1, 2)
	s := NewShapeSerializer()
	pooltest.Write(s, want)
	payload := s.Bytes()
	s.Close()

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				abandon(abandoned[(g+i)%len(abandoned)])

				d := NewShapeDeserializer(payload)
				got, err := pooltest.Read(d)
				Release(d)
				if err != nil {
					t.Errorf("after %q: %v", abandoned[(g+i)%len(abandoned)], err)
					return
				}
				if !got.Equal(want) {
					t.Errorf("after %q: got %+v, want %+v", abandoned[(g+i)%len(abandoned)], got, want)
					return
				}
			}
		}()
	}
	wg.Wait()
}
