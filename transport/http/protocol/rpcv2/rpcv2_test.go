package rpcv2

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/internal/serde"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type closeCountingDeserializer struct {
	smithy.ShapeDeserializer
	closed *int
}

func (d closeCountingDeserializer) Close() {
	*d.closed++
	serde.Close(d.ShapeDeserializer)
}

type testModeledError struct {
	deserialized bool
}

func (e *testModeledError) Error() string { return "test modeled error" }

func (e *testModeledError) Deserialize(smithy.ShapeDeserializer) error {
	e.deserialized = true
	return nil
}

func TestDeserializeError_ClosesModeledErrorDeserializer(t *testing.T) {
	service := smithy.NewServiceSchema(
		smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "TestService"}, smithy.ShapeTypeService, 0),
		"2020-01-01",
	)
	types := &smithy.TypeRegistry{
		Entries: map[string]*smithy.TypeRegistryEntry{
			"com.example#TestError": smithy.RegistryEntry[testModeledError](
				smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "TestError"}, smithy.ShapeTypeStructure, 0),
			),
		},
	}

	p := NewJSON(service)
	var closed int
	newDeserializer := p.codec.newDeserializer
	p.codec.newDeserializer = func(b []byte) smithy.ShapeDeserializer {
		return closeCountingDeserializer{ShapeDeserializer: newDeserializer(b), closed: &closed}
	}

	resp := &smithyhttp.Response{Response: &http.Response{
		StatusCode: 400,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"__type":"com.example#TestError","message":"boom"}`)),
	}}

	err := p.deserializeError(types, resp)

	var modeled *testModeledError
	if !errors.As(err, &modeled) {
		t.Fatalf("expected modeled error, got %T: %v", err, err)
	}
	if !modeled.deserialized {
		t.Fatalf("expected modeled error to be deserialized")
	}
	if closed != 1 {
		t.Fatalf("expected deserializer to be closed once, got %d", closed)
	}
}
