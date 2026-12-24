package json

import (
	"errors"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	"github.com/aws/smithy-go/prelude"
)

type mockDocumentMarshaler struct {
	p   []byte
	err error
}

func (m mockDocumentMarshaler) MarshalSmithyDocument() ([]byte, error) { return m.p, m.err }

func documentSchema() *smithy.Schema {
	root := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "DocumentInput"}, smithy.ShapeTypeStructure, 2)
	root.AddMember("doc", prelude.Document)
	root.AddMember("name", prelude.String)
	return root
}

func TestWriteDocument_Opaque(t *testing.T) {
	root := documentSchema()

	cases := map[string]document.Value{
		"marshaler":         document.Opaque{Value: mockDocumentMarshaler{p: []byte(`{"a":1}`)}},
		"marshaler pointer": &document.Opaque{Value: mockDocumentMarshaler{p: []byte(`{"a":1}`)}},
		"go value":          document.Opaque{Value: map[string]any{"a": 1}},
	}
	for name, v := range cases {
		t.Run(name, func(t *testing.T) {
			s := NewShapeSerializer()
			defer s.Close()
			s.WriteStruct(root)
			s.WriteDocument(root.Member("doc"), v)
			s.CloseStruct()

			if err := s.SerializationError(); err != nil {
				t.Fatalf("SerializationError() = %v, want nil", err)
			}
			if want := `{"doc":{"a":1}}`; string(s.Bytes()) != want {
				t.Errorf("got %s, want %s", s.Bytes(), want)
			}
		})
	}
}

// A document that can't be encoded is reported, not written as a member with
// no value.
func TestWriteDocument_OpaqueRecordsError(t *testing.T) {
	root := documentSchema()
	errMarshal := errors.New("marshal failed")

	cases := map[string]struct {
		value   document.Value
		wantErr func(error) bool
	}{
		"marshaler": {
			value:   document.Opaque{Value: mockDocumentMarshaler{err: errMarshal}},
			wantErr: func(err error) bool { return errors.Is(err, errMarshal) },
		},
		"marshaler pointer": {
			value:   &document.Opaque{Value: mockDocumentMarshaler{err: errMarshal}},
			wantErr: func(err error) bool { return errors.Is(err, errMarshal) },
		},
		"go value": {
			value: document.Opaque{Value: map[string]any{"at": time.Unix(0, 0)}},
			wantErr: func(err error) bool {
				var invalid *document.InvalidMarshalError
				return errors.As(err, &invalid)
			},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := NewShapeSerializer()
			defer s.Close()
			s.WriteStruct(root)
			s.WriteDocument(root.Member("doc"), c.value)
			s.WriteString(root.Member("name"), "n")
			s.CloseStruct()

			if err := s.SerializationError(); !c.wantErr(err) {
				t.Errorf("SerializationError() = %v, want the document error", err)
			}
			if want := `{"name":"n"}`; string(s.Bytes()) != want {
				t.Errorf("got %s, want %s", s.Bytes(), want)
			}
		})
	}
}
