package eventstream

import (
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
)

func TestShapeSerializer_StringPayloadDoesNotAliasInput(t *testing.T) {
	event := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "TextEvent"}, smithy.ShapeTypeStructure, 1)
	member := event.AddMember("Text", prelude.String, &traits.EventPayload{})

	// build the string on the heap so writing through an alias would not fault
	input := string([]byte("body"))

	var msg Message
	s := NewShapeSerializer(&msg, nil)
	s.WriteString(member, input)

	if string(msg.Payload) != "body" {
		t.Fatalf("payload = %q, want %q", msg.Payload, "body")
	}
	msg.Payload[0] = 'x'
	if input != "body" {
		t.Errorf("input string changed to %q after writing to the payload", input)
	}
}
