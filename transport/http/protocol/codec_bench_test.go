package protocol_test

import (
	"bytes"
	"testing"

	"github.com/aws/smithy-go"
	internaleventstream "github.com/aws/smithy-go/internal/eventstream"
	"github.com/aws/smithy-go/prelude"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

var benchEvent = smithy.NewSchema(smithy.ShapeID{Namespace: "bench", Name: "Chunk"}, smithy.ShapeTypeStructure, 2)
var benchText = benchEvent.AddMember("Text", prelude.String)
var benchIndex = benchEvent.AddMember("Index", prelude.Integer)

var benchUnion = func() *smithy.Schema {
	u := smithy.NewSchema(smithy.ShapeID{Namespace: "bench", Name: "Stream"}, smithy.ShapeTypeUnion, 1)
	u.AddMember("chunk", benchEvent)
	return u
}()

type chunk struct {
	text  string
	index int32
}

func (c *chunk) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(benchEvent)
	s.WriteString(benchText, c.text)
	s.WriteInt32(benchIndex, c.index)
	s.CloseStruct()
}

func (c *chunk) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, benchEvent, func(m *smithy.Schema) error {
		switch m {
		case benchText:
			return d.ReadString(m, &c.text)
		case benchIndex:
			return d.ReadInt32(m, &c.index)
		}
		return nil
	})
}

func benchCodec() *internaleventstream.Codec {
	return &internaleventstream.Codec{
		Serializer:   func() smithy.ShapeSerializer { return internaljson.NewShapeSerializer() },
		Deserializer: func(p []byte) smithy.ShapeDeserializer { return internaljson.NewShapeDeserializer(p) },
		ContentType:  "application/json",
	}
}

var benchValue = &chunk{text: "a short token of model output, streamed", index: 7}

func BenchmarkCodecSerialize(b *testing.B) {
	c := benchCodec()
	variant := benchUnion.Member("chunk")
	var w bytes.Buffer
	b.ReportAllocs()
	for b.Loop() {
		w.Reset()
		if err := c.SerializeEventMessage(benchUnion, variant, benchValue, &w); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCodecDeserialize(b *testing.B) {
	c := benchCodec()
	var w bytes.Buffer
	if err := c.SerializeEventMessage(benchUnion, benchUnion.Member("chunk"), benchValue, &w); err != nil {
		b.Fatal(err)
	}
	types := &smithy.TypeRegistry{Entries: map[string]*smithy.TypeRegistryEntry{
		"bench#Chunk": smithy.RegistryEntry[chunk](benchEvent),
	}}
	msg := w.Bytes()
	r := bytes.NewReader(msg)
	b.ReportAllocs()
	for b.Loop() {
		r.Reset(msg)
		if _, err := c.DeserializeEventMessage(benchUnion, types, r); err != nil {
			b.Fatal(err)
		}
	}
}
