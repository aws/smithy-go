package rpcv2cbor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/aws/smithy-go/encoding/cbor"
	"github.com/aws/smithy-go/ptr"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// Shared helpers for the waiter tests (waiter_*_test.go). The waiters are
// modeled in codegen/smithy-go-kitchensink-test/model/waiters.smithy.

const (
	waiterTestDelay   = time.Millisecond
	waiterTestMaxWait = 5 * time.Second
)

// waiterResponse is one scripted DescribeWidget response. The body is written
// as JSON for readability and sent as CBOR.
type waiterResponse struct {
	status int
	body   string
}

func ok(body string) waiterResponse { return waiterResponse{status: 200, body: body} }

func apiError(code, message string) waiterResponse {
	return waiterResponse{
		status: 400,
		body:   fmt.Sprintf(`{"__type":"smithy.go.kitchensinktest#%s","message":%q}`, code, message),
	}
}

// newWaiterTestClient returns a client that answers with resps in order, and
// a counter of how many requests it served.
func newWaiterTestClient(t *testing.T, resps ...waiterResponse) (*Client, *int) {
	t.Helper()
	calls := 0
	client := New(Options{
		BaseEndpoint: ptr.String("https://kitchensink.example.com"),
		HTTPClient: smithyhttp.ClientDoFunc(func(r *http.Request) (*http.Response, error) {
			if calls >= len(resps) {
				return nil, fmt.Errorf("unexpected request %d, only %d responses scripted", calls+1, len(resps))
			}
			resp := resps[calls]
			calls++
			body := cbor.Encode(jsonToCBOR(t, resp.body))
			return &http.Response{
				StatusCode: resp.status,
				Header: http.Header{
					"Content-Type":    []string{"application/cbor"},
					"Smithy-Protocol": []string{"rpc-v2-cbor"},
				},
				Body:          io.NopCloser(bytes.NewReader(body)),
				ContentLength: int64(len(body)),
				Request:       r,
			}, nil
		}),
	})
	return client, &calls
}

// jsonToCBOR converts a JSON document to the equivalent CBOR value. Numbers
// must be non-negative integers, which is all the waiter models use.
func jsonToCBOR(t *testing.T, doc string) cbor.Value {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader([]byte(doc)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode scripted body %q: %v", doc, err)
	}
	return toCBOR(t, v)
}

func toCBOR(t *testing.T, v any) cbor.Value {
	switch v := v.(type) {
	case nil:
		return &cbor.Nil{}
	case bool:
		return cbor.Bool(v)
	case string:
		return cbor.String(v)
	case json.Number:
		n, err := v.Int64()
		if err != nil || n < 0 {
			t.Fatalf("unsupported number %s in scripted body", v)
		}
		return cbor.Uint(n)
	case []any:
		l := cbor.List{}
		for _, e := range v {
			l = append(l, toCBOR(t, e))
		}
		return l
	case map[string]any:
		m := cbor.Map{}
		for k, e := range v {
			m[k] = toCBOR(t, e)
		}
		return m
	}
	t.Fatalf("unsupported JSON value %T", v)
	return nil
}

// checkWaiterOutcome checks a waiter result: wantErr == "" means success,
// otherwise err must have exactly that text. wantCalls is the number of
// attempts the waiter should have made.
func checkWaiterOutcome(t *testing.T, err error, wantErr string, calls, wantCalls int) {
	t.Helper()
	if wantErr == "" && err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if wantErr != "" {
		if err == nil {
			t.Fatalf("expected error %q, got success", wantErr)
		}
		if err.Error() != wantErr {
			t.Errorf("error text:\n got: %s\nwant: %s", err.Error(), wantErr)
		}
	}
	if calls != wantCalls {
		t.Errorf("expected %d attempts, got %d", wantCalls, calls)
	}
}
