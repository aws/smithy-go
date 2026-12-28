// The protocols pool their serializers, deserializers and response buffers.
// These checks run requests and responses through each protocol from many
// goroutines, keep every result, and compare them afterwards with what one
// goroutine produced. Run them with -race as well.
package protocol_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const (
	poolGoroutines = 8
	poolIterations = 12
)

// poolItems returns items that are distinct for each seed. Some counts make a
// body larger than the 64KB that a pooled serializer keeps.
func poolItems(seed int) []item {
	counts := []int{1, 2, 7, 400}
	items := newItems(counts[seed%len(counts)])
	for i := range items {
		items[i].name = "item-" + strconv.Itoa(seed) + "-" + strconv.Itoa(i) + " \"quoted\" & <escaped>"
		items[i].blob = bytes.Repeat([]byte{byte(seed + i)}, 32)
		// one entry, as map order would otherwise change the bytes
		items[i].attrs = map[string]string{"seed": strconv.Itoa(seed)}
	}
	return items
}

func concurrently(f func(seed int)) {
	var wg sync.WaitGroup
	for g := 0; g < poolGoroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < poolIterations; i++ {
				f(g*poolIterations + i)
			}
		}()
	}
	wg.Wait()
}

func TestConcurrentSerializeRequest(t *testing.T) {
	for _, c := range cases() {
		t.Run(c.name, func(t *testing.T) {
			serialize := func(seed int) (*smithyhttp.Request, error) {
				var in smithy.Serializable = &body{poolItems(seed)}
				if c.rest {
					in = &restInput{poolItems(seed)}
				}
				r := newRequest()
				return r, c.p.SerializeRequest(context.Background(), c.op, in, r)
			}
			read := func(r *smithyhttp.Request) []byte {
				b, err := io.ReadAll(r.GetStream())
				if err != nil {
					t.Error(err)
				}
				return b
			}

			want := make([][]byte, poolGoroutines*poolIterations)
			for seed := range want {
				r, err := serialize(seed)
				if err != nil {
					t.Fatal(err)
				}
				want[seed] = read(r)
			}

			// bodies are read only once every request has been serialized
			got := make([]*smithyhttp.Request, len(want))
			concurrently(func(seed int) {
				r, err := serialize(seed)
				if err != nil {
					t.Error(err)
					return
				}
				got[seed] = r
				runtime.Gosched()
			})
			if t.Failed() {
				return
			}

			for seed, r := range got {
				if b := read(r); !bytes.Equal(b, want[seed]) {
					t.Errorf("seed %d: body differs, %d bytes against %d", seed, len(b), len(want[seed]))
				}
			}
		})
	}
}

func TestConcurrentDeserializeResponse(t *testing.T) {
	types := &smithy.TypeRegistry{}
	for _, c := range cases() {
		t.Run(c.name, func(t *testing.T) {
			payloads := make([][]byte, poolGoroutines*poolIterations)
			for seed := range payloads {
				payloads[seed] = responsePayload(t, c, 1+seed%9)
				// same length, as CBOR strings are length-prefixed
				payloads[seed] = bytes.ReplaceAll(payloads[seed], []byte("item-"), fmt.Appendf(nil, "i%03d-", seed))
			}

			deserialize := func(seed int) (smithy.Deserializable, error) {
				// the protocol may not retain the body it reads
				payload := bytes.Clone(payloads[seed])
				resp := &smithyhttp.Response{Response: &http.Response{
					StatusCode:    200,
					Header:        http.Header{},
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(bytes.NewReader(payload)),
				}}
				var out smithy.Deserializable = &body{}
				if c.rest {
					out = &restOutput{}
				}
				err := c.p.DeserializeResponse(context.Background(), c.op, types, resp, out)
				return out, err
			}

			want := make([]smithy.Deserializable, len(payloads))
			for seed := range want {
				out, err := deserialize(seed)
				if err != nil {
					t.Fatal(err)
				}
				want[seed] = out
			}

			got := make([]smithy.Deserializable, len(payloads))
			concurrently(func(seed int) {
				out, err := deserialize(seed)
				if err != nil {
					t.Error(err)
					return
				}
				got[seed] = out
				runtime.Gosched()
			})
			if t.Failed() {
				return
			}

			for seed := range got {
				if !reflect.DeepEqual(got[seed], want[seed]) {
					t.Errorf("seed %d: output changed", seed)
				}
			}
		})
	}
}
