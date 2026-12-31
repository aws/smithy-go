package rpcv2

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

func TestSerializeRequestHeaders(t *testing.T) {
	for name, tc := range map[string]struct {
		queryCompatible bool
		in              smithy.Serializable
		op              *smithy.OperationSchema
		want            http.Header
	}{
		"payload": {
			in: benchInputValue{},
			op: benchOp,
			want: http.Header{
				"Smithy-Protocol": {"rpc-v2-cbor"},
				"Accept":          {"application/cbor"},
				"Content-Type":    {"application/cbor"},
			},
		},
		"query compatible": {
			queryCompatible: true,
			in:              benchInputValue{},
			op:              benchOp,
			want: http.Header{
				"Smithy-Protocol":   {"rpc-v2-cbor"},
				"Accept":            {"application/cbor"},
				"Content-Type":      {"application/cbor"},
				"X-Amzn-Query-Mode": {"true"},
			},
		},
		"no input": {
			in: benchInputValue{},
			op: smithy.NewOperationSchema(benchOp.Schema, nil, nil),
			want: http.Header{
				"Smithy-Protocol": {"rpc-v2-cbor"},
				"Accept":          {"application/cbor"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var ts []smithy.Trait
			if tc.queryCompatible {
				ts = append(ts, &traits.AWSQueryCompatible{})
			}
			p := NewCBOR(smithy.NewServiceSchema(
				smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Service"}, smithy.ShapeTypeService, 0, ts...),
				"2020-01-01",
			))
			ctx := middleware.WithOperationName(context.Background(), "Op")
			req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
			if err := p.SerializeRequest(ctx, tc.op, tc.in, req); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(req.Header, tc.want) {
				t.Fatalf("headers: got %v, want %v", req.Header, tc.want)
			}

			// appending to one header must not change another
			for k := range tc.want {
				req.Header.Add(k, "extra")
			}
			for k, v := range tc.want {
				if got := req.Header[k]; len(got) != 2 || got[0] != v[0] || got[1] != "extra" {
					t.Errorf("%s after add: got %v", k, got)
				}
			}
		})
	}
}
