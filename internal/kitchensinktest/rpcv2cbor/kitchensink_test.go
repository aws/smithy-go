package rpcv2cbor

import (
	"bytes"
	"io"
	"net/http"
	"testing"

	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/aws/smithy-go/ptr"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// Shared helpers for the hand-written tests in this package. Everything else
// in this directory, other than *_test.go files, is generated: regenerate with
// `./gradlew build` in codegen/.

// capturedRequest is what the scripted HTTP client saw on the wire.
type capturedRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// newTestClient returns a client whose HTTP client records the outgoing
// request and replies with the given status and CBOR-encoded body. A nil body
// sends an empty response body.
func newTestClient(t *testing.T, status int, body cbor.Value) (*Client, *capturedRequest) {
	t.Helper()

	var respBody []byte
	if body != nil {
		respBody = cbor.Encode(body)
	}

	captured := &capturedRequest{}
	client := New(Options{
		BaseEndpoint: ptr.String("https://kitchensink.example.com"),
		HTTPClient: smithyhttp.ClientDoFunc(func(r *http.Request) (*http.Response, error) {
			captured.Method = r.Method
			captured.Path = r.URL.Path
			captured.Header = r.Header.Clone()
			if r.Body != nil {
				b, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read request body: %v", err)
				}
				captured.Body = b
			}

			return &http.Response{
				StatusCode: status,
				Header: http.Header{
					"Content-Type":    []string{"application/cbor"},
					"Smithy-Protocol": []string{"rpc-v2-cbor"},
				},
				Body:          io.NopCloser(bytes.NewReader(respBody)),
				ContentLength: int64(len(respBody)),
				Request:       r,
			}, nil
		}),
	})
	return client, captured
}

// decodeCBORMap decodes a request body that is expected to be a CBOR map.
func decodeCBORMap(t *testing.T, p []byte) cbor.Map {
	t.Helper()

	v, err := cbor.Decode(p)
	if err != nil {
		t.Fatalf("decode cbor: %v", err)
	}
	m, ok := v.(cbor.Map)
	if !ok {
		t.Fatalf("expected cbor map, got %T", v)
	}
	return m
}
