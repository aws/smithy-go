package http

import (
	"context"
	"io"
	"testing"

	"github.com/aws/smithy-go"
)

type discardProtocol struct{ ClientProtocol }

func (discardProtocol) SerializeEventMessage(*smithy.Schema, *smithy.Schema, smithy.Serializable, io.Writer) error {
	return nil
}

type discardStream struct{}

func (discardStream) Write(p []byte) (int, error) { return len(p), nil }
func (discardStream) Close() error                { return nil }

func BenchmarkEventStreamWriterSend(b *testing.B) {
	w := NewEventStreamWriter(discardProtocol{}, nil, discardStream{})
	defer w.Close()
	ctx := context.Background()
	b.ReportAllocs()
	for b.Loop() {
		if err := w.Send(ctx, nil, nil); err != nil {
			b.Fatal(err)
		}
	}
}
