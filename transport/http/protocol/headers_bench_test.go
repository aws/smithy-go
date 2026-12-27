package protocol_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/aws/smithy-go/transport/http/protocol/restxml"
)

// a HeadObject-like output, bound entirely to headers
var headNames = []string{
	"accept-ranges", "cache-control", "content-disposition", "content-encoding",
	"content-language", "content-type", "etag", "x-amz-expiration",
	"x-amz-restore", "x-amz-server-side-encryption", "x-amz-storage-class",
	"x-amz-version-id",
}

var headSchema, headMembers = func() (*smithy.Schema, []*smithy.Schema) {
	sc := smithy.NewSchema(id("HeadOutput"), smithy.ShapeTypeStructure, len(headNames))
	var members []*smithy.Schema
	for _, n := range headNames {
		members = append(members, sc.AddMember(n, prelude.String, &traits.HTTPHeader{Name: n}))
	}
	return sc, members
}()

type headOutput struct{ values []string }

func (v *headOutput) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, headSchema, func(m *smithy.Schema) error {
		var s string
		if err := d.ReadString(m, &s); err != nil {
			return err
		}
		v.values = append(v.values, s)
		return nil
	})
}

func BenchmarkDeserializeHeaders(b *testing.B) {
	p := restxml.New(service)
	op := smithy.NewOperationSchema(
		smithy.NewSchema(id("Head"), smithy.ShapeTypeOperation, 0,
			&traits.HTTP{Method: "HEAD", URI: "/"}), headSchema, headSchema)
	header := http.Header{}
	for _, n := range headNames {
		header.Set(n, "some-value")
	}
	types := &smithy.TypeRegistry{}

	b.ReportAllocs()
	for b.Loop() {
		resp := &smithyhttp.Response{Response: &http.Response{
			StatusCode: 200,
			Header:     header,
			Body:       io.NopCloser(bytes.NewReader(nil)),
		}}
		out := &headOutput{values: make([]string, 0, len(headNames))}
		if err := p.DeserializeResponse(context.Background(), op, types, resp, out); err != nil {
			b.Fatal(err)
		}
		if len(out.values) != len(headNames) {
			b.Fatalf("got %d values", len(out.values))
		}
	}
}

// a response larger than the size of buffer that is pooled
func BenchmarkDeserializeLargeResponse(b *testing.B) {
	types := &smithy.TypeRegistry{}
	for _, c := range cases() {
		if c.name != "awsJson" && c.name != "rpcv2Cbor" {
			continue
		}
		b.Run(c.name+"/items=1000", func(b *testing.B) {
			payload := responsePayload(b, c, 1000)
			b.SetBytes(int64(len(payload)))
			b.ReportAllocs()
			for b.Loop() {
				resp := &smithyhttp.Response{Response: &http.Response{
					StatusCode:    200,
					Header:        http.Header{},
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(bytes.NewReader(payload)),
				}}
				if err := c.p.DeserializeResponse(context.Background(), c.op, types, resp, &body{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
