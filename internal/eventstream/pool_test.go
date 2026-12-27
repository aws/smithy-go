package eventstream

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aws/smithy-go/eventstream"
)

func TestPoolable(t *testing.T) {
	// header values are limited to 32767 bytes; four of these exceed the bound
	big := strings.Repeat("a", 20*1024)

	small := eventstream.Message{Payload: []byte("payload")}
	small.Headers.Set(eventstream.MessageTypeHeader, eventstream.StringValue(eventstream.EventMessageType))

	largePayload := eventstream.Message{Payload: bytes.Repeat([]byte("a"), maxPooledMessage+1)}

	largeHeaders := eventstream.Message{}
	for i := 0; i < 4; i++ {
		largeHeaders.Headers.Set(string(rune('a'+i)), eventstream.StringValue(big))
	}

	largeBytesHeaders := eventstream.Message{}
	for i := 0; i < 4; i++ {
		largeBytesHeaders.Headers.Set(string(rune('a'+i)), eventstream.BytesValue(big))
	}

	mixed := eventstream.Message{Payload: bytes.Repeat([]byte("a"), 50*1024)}
	mixed.Headers.Set("h", eventstream.StringValue(big))

	cases := map[string]struct {
		msg  eventstream.Message
		want bool
	}{
		"small":               {small, true},
		"large payload":       {largePayload, false},
		"large string header": {largeHeaders, false},
		"large bytes header":  {largeBytesHeaders, false},
		"headers and payload": {mixed, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := poolable(c.msg); got != c.want {
				t.Errorf("poolable = %v, want %v", got, c.want)
			}
			var buf bytes.Buffer
			if err := encodeMessage(&buf, c.msg); err != nil {
				t.Fatal(err)
			}
		})
	}
}
