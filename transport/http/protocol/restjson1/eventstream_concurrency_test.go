package restjson1

import (
	"bytes"
	"fmt"
	"io"
	"sync"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/eventstream"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
)

type blobEvent struct {
	schema *smithy.Schema
	value  []byte
}

func (e blobEvent) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(e.schema)
	s.WriteBlob(e.schema.Member("Chunk"), e.value)
	s.CloseStruct()
}

func eventStreamSchemas() (event, union *smithy.Schema) {
	event = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "ChunkEvent"}, smithy.ShapeTypeStructure, 1)
	event.AddMember("Chunk", prelude.Blob, &traits.EventPayload{})
	union = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "InputStream"}, smithy.ShapeTypeUnion, 1)
	union.AddMember("ChunkEvent", event)
	return event, union
}

func newTestProtocol() *Protocol {
	svc := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Service"}, smithy.ShapeTypeService, 0)
	return New(smithy.NewServiceSchema(svc, "1"))
}

// A client holds one protocol instance, so concurrent input event streams on
// that client serialize through it at the same time. Each stream must receive
// only its own, intact frames.
func TestSerializeEventMessage_ConcurrentStreams(t *testing.T) {
	event, union := eventStreamSchemas()
	p := newTestProtocol()

	const streams, events = 8, 500
	outs := make([]bytes.Buffer, streams)

	var wg sync.WaitGroup
	for s := 0; s < streams; s++ {
		wg.Add(1)
		go func(s int) {
			defer wg.Done()
			for i := 0; i < events; i++ {
				payload := []byte(fmt.Sprintf("stream-%d-event-%d", s, i))
				if err := p.SerializeEventMessage(union, union.Member("ChunkEvent"), blobEvent{event, payload}, &outs[s]); err != nil {
					t.Errorf("stream %d event %d: serialize: %v", s, i, err)
					return
				}
			}
		}(s)
	}
	wg.Wait()

	for s := range outs {
		dec := eventstream.NewDecoder()
		r := bytes.NewReader(outs[s].Bytes())
		for i := 0; i < events; i++ {
			msg, err := dec.Decode(r, nil)
			if err != nil {
				t.Fatalf("stream %d event %d: decode: %v", s, i, err)
			}
			if got, want := string(msg.Payload), fmt.Sprintf("stream-%d-event-%d", s, i); got != want {
				t.Fatalf("stream %d event %d: got payload %q, want %q", s, i, got, want)
			}
		}
		if r.Len() != 0 {
			t.Errorf("stream %d: %d unexpected trailing bytes", s, r.Len())
		}
	}
}

func BenchmarkSerializeEventMessage(b *testing.B) {
	event, union := eventStreamSchemas()
	p := newTestProtocol()
	payload := bytes.Repeat([]byte("x"), 320)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := p.SerializeEventMessage(union, union.Member("ChunkEvent"), blobEvent{event, payload}, io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}
