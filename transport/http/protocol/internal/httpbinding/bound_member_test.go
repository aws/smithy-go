package httpbinding

import (
	"net/http"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
	internalxml "github.com/aws/smithy-go/transport/http/protocol/internal/xml"
)

type headerBoundOutput struct {
	ETag string
	Name string
}

func headerBoundSchema() *smithy.Schema {
	out := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "HeaderBoundOutput"}, smithy.ShapeTypeStructure, 2)
	out.AddMember("etag", prelude.String, &traits.HTTPHeader{Name: "ETag"})
	out.AddMember("name", prelude.String)
	return out
}

func deserializeHeaderBound(d smithy.ShapeDeserializer, out *smithy.Schema, v *headerBoundOutput) error {
	return smithy.ReadStruct(d, out, func(ms *smithy.Schema) error {
		switch ms.MemberName() {
		case "etag":
			return d.ReadString(ms, &v.ETag)
		case "name":
			return d.ReadString(ms, &v.Name)
		}
		return nil
	})
}

func newXMLBody(t *testing.T, payload string) smithy.ShapeDeserializer {
	t.Helper()
	body, err := internalxml.NewShapeDeserializerAtElement([]byte(payload), "HeaderBoundOutput")
	if err != nil {
		t.Fatalf("build body deserializer: %v", err)
	}
	return body
}

// A member bound with @httpHeader is read from the header. An element of the
// same name in the response body must be ignored, otherwise it silently
// overwrites the header value.
func TestHeaderBoundMemberNotOverwrittenByBody(t *testing.T) {
	payload := `<HeaderBoundOutput><ETag>"body"</ETag><Name>key</Name></HeaderBoundOutput>`
	resp := &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Etag": []string{`"header"`}},
	}

	out := headerBoundSchema()
	d := NewShapeDeserializer(resp, newXMLBody(t, payload), nil)

	var v headerBoundOutput
	if err := deserializeHeaderBound(d, out, &v); err != nil {
		t.Fatalf("deserialize: %v", err)
	}
	if want := `"header"`; v.ETag != want {
		t.Errorf("ETag = %q, want %q from the header", v.ETag, want)
	}
	if want := "key"; v.Name != want {
		t.Errorf("Name = %q, want %q", v.Name, want)
	}
}

// With the header absent the member stays unset. The body element of the same
// name must not fill it in.
func TestHeaderBoundMemberNotReadFromBodyWhenHeaderMissing(t *testing.T) {
	payload := `<HeaderBoundOutput><ETag>"body"</ETag><Name>key</Name></HeaderBoundOutput>`
	resp := &http.Response{
		StatusCode: 200,
		Header:     http.Header{},
	}

	out := headerBoundSchema()
	d := NewShapeDeserializer(resp, newXMLBody(t, payload), nil)

	var v headerBoundOutput
	if err := deserializeHeaderBound(d, out, &v); err != nil {
		t.Fatalf("deserialize: %v", err)
	}
	if v.ETag != "" {
		t.Errorf("ETag = %q, want empty when the header is absent", v.ETag)
	}
	if want := "key"; v.Name != want {
		t.Errorf("Name = %q, want %q", v.Name, want)
	}
}

// The same rule holds for a JSON body: a member bound to a header is not read
// from a field of the same name.
func TestHeaderBoundMemberNotOverwrittenByJSONBody(t *testing.T) {
	payload := []byte(`{"etag":"body","name":"key"}`)
	resp := &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Etag": []string{`"header"`}},
	}

	out := headerBoundSchema()
	d := NewShapeDeserializer(resp, internaljson.NewShapeDeserializer(payload), nil)

	var v headerBoundOutput
	if err := deserializeHeaderBound(d, out, &v); err != nil {
		t.Fatalf("deserialize: %v", err)
	}
	if want := `"header"`; v.ETag != want {
		t.Errorf("ETag = %q, want %q from the header", v.ETag, want)
	}
	if want := "key"; v.Name != want {
		t.Errorf("Name = %q, want %q", v.Name, want)
	}
}
