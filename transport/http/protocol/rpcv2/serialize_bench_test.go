package rpcv2

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

var (
	benchString = smithy.NewSchema(smithy.ShapeID{Namespace: "smithy.api", Name: "String"}, smithy.ShapeTypeString, 0)
	benchInput  = func() *smithy.Schema {
		s := smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Input"}, smithy.ShapeTypeStructure, 2)
		s.AddMember("TableName", benchString)
		s.AddMember("Key", benchString)
		return s
	}()
	benchOp = smithy.NewOperationSchema(
		smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Op"}, smithy.ShapeTypeOperation, 0),
		benchInput, nil,
	)
)

type benchInputValue struct{}

func (benchInputValue) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(benchInput)
	s.WriteString(benchInput.Member("TableName"), "my-table")
	s.WriteString(benchInput.Member("Key"), "my-key")
	s.CloseStruct()
}

func newBenchProtocol() *Protocol {
	return NewCBOR(smithy.NewServiceSchema(
		smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Service"}, smithy.ShapeTypeService, 0),
		"2020-01-01",
	))
}

func newBenchRequest() *smithyhttp.Request {
	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	req.Header.Set("User-Agent", "test")
	return req
}

func TestSerializeRequest_SetsStream(t *testing.T) {
	p := newBenchProtocol()
	ctx := middleware.WithOperationName(context.Background(), "Op")
	req := newBenchRequest()
	hr := req.Request

	if err := p.SerializeRequest(ctx, benchOp, benchInputValue{}, req); err != nil {
		t.Fatal(err)
	}

	if req.Request != hr {
		t.Errorf("expected request to be updated in place")
	}
	if !req.IsStreamSeekable() {
		t.Errorf("expected seekable stream")
	}
	body, err := io.ReadAll(req.GetStream())
	if err != nil {
		t.Fatal(err)
	}
	if req.ContentLength != int64(len(body)) || len(body) == 0 {
		t.Errorf("ContentLength %d, body length %d", req.ContentLength, len(body))
	}
	if err := req.RewindStream(); err != nil {
		t.Fatal(err)
	}
	again, _ := io.ReadAll(req.GetStream())
	if !bytes.Equal(body, again) {
		t.Errorf("rewound body differs")
	}
	if got := req.Header.Get("Content-Type"); got != "application/cbor" {
		t.Errorf("Content-Type %q", got)
	}
	if got := req.Header.Get("User-Agent"); got != "test" {
		t.Errorf("User-Agent %q", got)
	}
	if req.Method != http.MethodPost || req.URL.Path != "/service/Service/operation/Op" {
		t.Errorf("method %q path %q", req.Method, req.URL.Path)
	}
}

func BenchmarkSerializeRequest(b *testing.B) {
	p := newBenchProtocol()
	ctx := middleware.WithOperationName(context.Background(), "Op")
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req := newBenchRequest()
		if err := p.SerializeRequest(ctx, benchOp, benchInputValue{}, req); err != nil {
			b.Fatal(err)
		}
	}
}
