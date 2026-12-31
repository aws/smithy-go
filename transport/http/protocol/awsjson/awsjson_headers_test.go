package awsjson

import (
	"context"
	"net/http"
	"reflect"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

func TestSerializeRequestHeaders(t *testing.T) {
	for name, tc := range map[string]struct {
		queryCompatible bool
		want            http.Header
	}{
		"default": {
			want: http.Header{
				"X-Amz-Target": {"Svc.Op"},
				"Content-Type": {"application/x-amz-json-1.0"},
			},
		},
		"query compatible": {
			queryCompatible: true,
			want: http.Header{
				"X-Amz-Target":      {"Svc.Op"},
				"Content-Type":      {"application/x-amz-json-1.0"},
				"X-Amzn-Query-Mode": {"true"},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var ts []smithy.Trait
			if tc.queryCompatible {
				ts = append(ts, &traits.AWSQueryCompatible{})
			}
			svc := smithy.NewServiceSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "com.example", Name: "Svc"}, smithy.ShapeTypeService, 0, ts...), "1")
			p := New10(svc)

			req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
			req.Header.Set("Content-Type", "text/plain")
			if err := p.SerializeRequest(context.Background(), newBenchOperation(), benchUnitInput{}, req); err != nil {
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
