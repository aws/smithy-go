package awsjson

import (
	"context"
	"testing"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type benchUnitInput struct{}

func (benchUnitInput) Serialize(smithy.ShapeSerializer) {}

func newBenchProtocol(version string) *Protocol {
	svc := smithy.NewServiceSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Svc"}, smithy.ShapeTypeService, 0), "1")
	return new(version, svc)
}

func newBenchOperation() *smithy.OperationSchema {
	return smithy.NewOperationSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Op"}, smithy.ShapeTypeOperation, 0), nil, nil)
}

func TestSerializeRequestContentType(t *testing.T) {
	for _, v := range []string{"1.0", "1.1"} {
		p := newBenchProtocol(v)
		req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
		if err := p.SerializeRequest(context.Background(), newBenchOperation(), benchUnitInput{}, req); err != nil {
			t.Fatal(err)
		}
		if got, want := req.Header.Get("Content-Type"), "application/x-amz-json-"+v; got != want {
			t.Errorf("content type: got %q, want %q", got, want)
		}
	}
}

func BenchmarkSerializeRequestHeaders(b *testing.B) {
	p := newBenchProtocol("1.0")
	op := newBenchOperation()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
		if err := p.SerializeRequest(context.Background(), op, benchUnitInput{}, req); err != nil {
			b.Fatal(err)
		}
	}
}
