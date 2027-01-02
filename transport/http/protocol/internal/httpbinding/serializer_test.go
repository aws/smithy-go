package httpbinding

import (
	"context"
	"encoding/json"
	"io"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

// payloadInput models an operation input whose only members are an
// @httpPayload structure and an @httpHeader, i.e. it has no unbound body
// members of its own. The payload structure contains a nested structure.
type payloadInput struct{}

func (payloadInput) Serialize(s smithy.ShapeSerializer) {
	out, payload, inner := payloadSchemas()

	s.WriteStruct(out)
	s.WriteString(out.Member("etag"), "__ETag__")

	s.WriteStruct(payload)
	s.WriteString(payload.Member("arn"), "__Arn__")
	s.WriteStruct(payload.Member("inner"))
	s.WriteString(inner.Member("changeType"), "DOWNGRADE")
	s.CloseStruct()
	// these come after the nested struct: if its closing brace is dropped
	// they end up nested inside of it
	s.WriteString(payload.Member("status"), "PENDING_APPROVAL")
	s.CloseStruct()

	s.CloseStruct()
}

func payloadSchemas() (out, payload, inner *smithy.Schema) {
	inner = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Inner"}, smithy.ShapeTypeStructure, 1)
	inner.AddMember("changeType", prelude.String)

	payload = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Payload"}, smithy.ShapeTypeStructure, 3)
	payload.AddMember("arn", prelude.String)
	payload.AddMember("inner", inner)
	payload.AddMember("status", prelude.String)

	out = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Input"}, smithy.ShapeTypeStructure, 2,
		&traits.HTTP{Method: "POST", URI: "/"})
	out.AddMember("payload", payload, &traits.HTTPPayload{})
	out.AddMember("etag", prelude.String, &traits.HTTPHeader{Name: "ETag"})
	return out, payload, inner
}

// An input with no body members of its own suppresses the top-level struct
// delimiters, since the body comes entirely from the @httpPayload member.
// That suppression must not be applied to structs nested inside the payload:
// prior to the fix for this, the first nested CloseStruct consumed the
// top-level suppression flag and its closing brace was dropped, so members
// following the nested struct were emitted inside of it.
func TestSerializeNestedStructInPayload(t *testing.T) {
	out, _, _ := payloadSchemas()

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	s, err := NewShapeSerializer(out, req, internaljson.NewShapeSerializer())
	if err != nil {
		t.Fatal(err)
	}

	in := payloadInput{}
	in.Serialize(s)
	if err := s.Build(nil, "application/json"); err != nil {
		t.Fatal(err)
	}

	built := req.Build(context.Background())
	body, err := io.ReadAll(built.Body)
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal body %s: %v", body, err)
	}

	expect := map[string]any{
		"arn":    "__Arn__",
		"status": "PENDING_APPROVAL",
		"inner": map[string]any{
			"changeType": "DOWNGRADE",
		},
	}
	if !jsonEqual(got, expect) {
		t.Errorf("body mismatch\n\tgot:    %s\n\texpect: %v", body, expect)
	}
	if v := built.Header.Get("ETag"); v != "__ETag__" {
		t.Errorf("ETag: expect %q, got %q", "__ETag__", v)
	}
}

func jsonEqual(a, b any) bool {
	ab, err := json.Marshal(a)
	if err != nil {
		return false
	}
	bb, err := json.Marshal(b)
	if err != nil {
		return false
	}
	return string(ab) == string(bb)
}

// bigInteger and bigDecimal members honor their HTTP bindings the same way
// the other numeric types do, rather than always going to the body.
func TestSerializeBignumBindings(t *testing.T) {
	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "BigInput"}, smithy.ShapeTypeStructure, 5,
		&traits.HTTP{Method: "POST", URI: "/items/{label}"})
	in.AddMember("label", prelude.BigDecimal, &traits.HTTPLabel{})
	in.AddMember("header", prelude.BigInteger, &traits.HTTPHeader{Name: "X-Big"})
	in.AddMember("query", prelude.BigDecimal, &traits.HTTPQuery{Name: "big"})
	in.AddMember("body", prelude.BigInteger)
	in.AddMember("bodyDecimal", prelude.BigDecimal)

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
	if err != nil {
		t.Fatal(err)
	}

	bigInt := func(v string) *big.Int {
		n, _ := new(big.Int).SetString(v, 10)
		return n
	}
	s.WriteStruct(in)
	s.WriteBigDecimal(in.Member("label"), &smithy.BigDecimal{Mantissa: bigInt("15"), Exp: 3})
	s.WriteBigInt(in.Member("header"), bigInt("-123456789012345678901234567890"))
	s.WriteBigDecimal(in.Member("query"), &smithy.BigDecimal{Mantissa: bigInt("12300"), Exp: -2004})
	s.WriteBigInt(in.Member("body"), bigInt("42"))
	s.WriteBigDecimal(in.Member("bodyDecimal"), &smithy.BigDecimal{Mantissa: bigInt("150"), Exp: -2})
	s.CloseStruct()
	if err := s.Build(nil, "application/json"); err != nil {
		t.Fatal(err)
	}

	built := req.Build(context.Background())
	if got, want := built.URL.EscapedPath(), "/items/1.5E%2B4"; got != want {
		t.Errorf("path: got %q, want %q", got, want)
	}
	if got, want := built.Header.Get("X-Big"), "-123456789012345678901234567890"; got != want {
		t.Errorf("header: got %q, want %q", got, want)
	}
	if got, want := built.URL.Query().Get("big"), "1.2300E-2000"; got != want {
		t.Errorf("query: got %q, want %q", got, want)
	}

	body, err := io.ReadAll(built.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), `{"body":42,"bodyDecimal":1.50}`; got != want {
		t.Errorf("body: got %s, want %s", got, want)
	}
}

// A bound value with too many digits is not written and is reported through
// SerializationError.
func TestSerializeBignumBindings_DigitLimit(t *testing.T) {
	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "BigInput"}, smithy.ShapeTypeStructure, 2,
		&traits.HTTP{Method: "POST", URI: "/"})
	in.AddMember("header", prelude.BigInteger, &traits.HTTPHeader{Name: "X-Big"})
	in.AddMember("body", prelude.BigInteger)

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
	if err != nil {
		t.Fatal(err)
	}

	tooBig := new(big.Int).Exp(big.NewInt(10), big.NewInt(4300), nil)
	s.WriteStruct(in)
	s.WriteBigInt(in.Member("header"), tooBig)
	s.WriteBigInt(in.Member("body"), tooBig)
	s.CloseStruct()

	if err := s.SerializationError(); err == nil {
		t.Error("SerializationError() = nil, want digit limit error")
	}
	if err := s.Build(nil, "application/json"); err != nil {
		t.Fatal(err)
	}
	if v := req.Build(context.Background()).Header.Get("X-Big"); v != "" {
		t.Errorf("header was written: %.20q", v)
	}
}

// A nil element of a bound list has no text to write and must not fall
// through to the body.
func TestSerializeBignumBindings_NilListElement(t *testing.T) {
	list := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "BigList"}, smithy.ShapeTypeList, 1)
	list.AddMember("member", prelude.BigInteger)

	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "BigInput"}, smithy.ShapeTypeStructure, 2,
		&traits.HTTP{Method: "POST", URI: "/"})
	in.AddMember("header", list, &traits.HTTPHeader{Name: "X-Big"})
	in.AddMember("body", prelude.BigInteger)

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
	if err != nil {
		t.Fatal(err)
	}

	s.WriteStruct(in)
	s.WriteList(in.Member("header"))
	s.WriteBigInt(list.Member("member"), big.NewInt(1))
	s.WriteBigInt(list.Member("member"), nil)
	s.WriteBigInt(list.Member("member"), big.NewInt(2))
	s.CloseList()
	s.WriteBigInt(in.Member("body"), big.NewInt(42))
	s.CloseStruct()
	if err := s.Build(nil, "application/json"); err != nil {
		t.Fatal(err)
	}

	built := req.Build(context.Background())
	if got, want := built.Header.Values("X-Big"), []string{"1", "2"}; !slices.Equal(got, want) {
		t.Errorf("header: got %q, want %q", got, want)
	}
	body, err := io.ReadAll(built.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(body), `{"body":42}`; got != want {
		t.Errorf("body: got %s, want %s", got, want)
	}
}

func TestSerializeBignumBindings_NilMantissa(t *testing.T) {
	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "BigInput"}, smithy.ShapeTypeStructure, 1,
		&traits.HTTP{Method: "POST", URI: "/"})
	in.AddMember("body", prelude.BigDecimal)

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
	if err != nil {
		t.Fatal(err)
	}

	s.WriteStruct(in)
	s.WriteBigDecimal(in.Member("body"), &smithy.BigDecimal{})
	s.CloseStruct()

	if err := s.SerializationError(); err == nil {
		t.Error("SerializationError() = nil, want nil Mantissa error")
	}
}

// A document that can't be encoded is reported whether it is the whole payload
// or a member of the body.
func TestSerializeDocument_RecordsError(t *testing.T) {
	cases := map[string][]smithy.Trait{
		"payload": {&traits.HTTPPayload{}},
		"body":    nil,
	}
	for name, memberTraits := range cases {
		t.Run(name, func(t *testing.T) {
			in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "DocumentInput"}, smithy.ShapeTypeStructure, 1,
				&traits.HTTP{Method: "POST", URI: "/"})
			in.AddMember("doc", prelude.Document, memberTraits...)

			req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
			s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
			if err != nil {
				t.Fatal(err)
			}

			s.WriteStruct(in)
			s.WriteDocument(in.Member("doc"), document.Opaque{Value: time.Unix(0, 0)})
			s.CloseStruct()

			if err := s.SerializationError(); err == nil {
				t.Error("SerializationError() = nil, want unsupported type error")
			}
		})
	}
}

// labelSchema models an S3-style input whose path is "/{Bucket}/{Key+}".
func labelSchema() *smithy.Schema {
	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "LabelInput"}, smithy.ShapeTypeStructure, 2,
		&traits.HTTP{Method: "GET", URI: "/{Bucket}/{Key+}"})
	in.AddMember("Bucket", prelude.String, &traits.HTTPLabel{})
	in.AddMember("Key", prelude.String, &traits.HTTPLabel{})
	return in
}

// An empty label is rejected rather than collapsing the path, which would turn
// e.g. an S3 object operation ("/bucket/key") into a bucket operation
// ("/bucket/").
func TestSerializeLabel(t *testing.T) {
	cases := map[string]struct {
		bucket, key string
		wantErr     string
		wantPath    string
	}{
		"non-empty": {
			bucket:   "bucket",
			key:      "a/b c.txt",
			wantPath: "/bucket/a/b%20c.txt",
		},
		"empty greedy label": {
			bucket:  "bucket",
			key:     "",
			wantErr: "input member Key must not be empty",
		},
		"empty label": {
			bucket:  "",
			key:     "key",
			wantErr: "input member Bucket must not be empty",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			in := labelSchema()
			req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
			s, err := NewShapeSerializer(in, req, internaljson.NewShapeSerializer())
			if err != nil {
				t.Fatal(err)
			}

			s.WriteStruct(in)
			s.WriteString(in.Member("Bucket"), c.bucket)
			s.WriteString(in.Member("Key"), c.key)
			s.CloseStruct()

			err = s.SerializationError()
			if c.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error %q, got none", c.wantErr)
				}
				if got := err.Error(); got != c.wantErr {
					t.Errorf("error: got %q, want %q", got, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("expect no error, got %v", err)
			}

			if err := s.Build(nil, "application/json"); err != nil {
				t.Fatal(err)
			}
			built := req.Build(context.Background())
			if got := built.URL.EscapedPath(); got != c.wantPath {
				t.Errorf("path: got %q, want %q", got, c.wantPath)
			}
		})
	}
}
