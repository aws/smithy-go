package awsquery

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type failing struct{}

func (failing) Deserialize(smithy.ShapeDeserializer) error { return io.ErrUnexpectedEOF }

func TestDeserializeResponse_ErrorType(t *testing.T) {
	op := smithy.NewOperationSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Op"}, smithy.ShapeTypeOperation, 0), nil, nil)
	p := New(smithy.NewServiceSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "S"}, smithy.ShapeTypeService, 0), "1"))
	resp := &smithyhttp.Response{Response: &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`<OpResult/>`))}}

	err := p.DeserializeResponse(context.Background(), op, nil, resp, failing{})
	var derr *smithy.DeserializationError
	if !errors.As(err, &derr) {
		t.Errorf("want DeserializationError, got %T %v", err, err)
	}
}
