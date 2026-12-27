package protocol_test

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/eventstream"
	internaleventstream "github.com/aws/smithy-go/internal/eventstream"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

var (
	allHdr     = smithy.NewSchema(id("AllHeaders"), smithy.ShapeTypeStructure, 8)
	hBool      = allHdr.AddMember("B", prelude.Boolean, &traits.EventHeader{})
	hByte      = allHdr.AddMember("I8", prelude.Byte, &traits.EventHeader{})
	hShort     = allHdr.AddMember("I16", prelude.Short, &traits.EventHeader{})
	hInt       = allHdr.AddMember("I32", prelude.Integer, &traits.EventHeader{})
	hLong      = allHdr.AddMember("I64", prelude.Long, &traits.EventHeader{})
	hStr       = allHdr.AddMember("S", prelude.String, &traits.EventHeader{})
	hBlob      = allHdr.AddMember("Bl", prelude.Blob, &traits.EventHeader{})
	hTime      = allHdr.AddMember("T", prelude.Timestamp, &traits.EventHeader{})
	textEvent  = smithy.NewSchema(id("TextEvent"), smithy.ShapeTypeStructure, 1)
	textData   = textEvent.AddMember("Text", prelude.String, &traits.EventPayload{})
	evInner    = smithy.NewSchema(id("EvInner"), smithy.ShapeTypeStructure, 1)
	evName     = evInner.AddMember("Name", prelude.String)
	structEv   = smithy.NewSchema(id("StructEvent"), smithy.ShapeTypeStructure, 1)
	structData = structEv.AddMember("Data", evInner, &traits.EventPayload{})
	evUnion    = smithy.NewSchema(id("EvUnion"), smithy.ShapeTypeUnion, 4)
	_          = evUnion.AddMember("headers", allHdr)
	_          = evUnion.AddMember("text", textEvent)
	_          = evUnion.AddMember("struct", structEv)
	_          = evUnion.AddMember("oops", prelude.String)
)

type headerEvent struct {
	b    bool
	i8   int8
	i16  int16
	i32  int32
	i64  int64
	s    string
	blob []byte
	t    time.Time
}

func (e *headerEvent) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(allHdr)
	s.WriteBool(hBool, true)
	s.WriteInt8(hByte, 1)
	s.WriteInt16(hShort, 2)
	s.WriteInt32(hInt, 3)
	s.WriteInt64(hLong, 4)
	s.WriteString(hStr, "value")
	s.WriteBlob(hBlob, []byte("blob"))
	s.WriteTime(hTime, time.Unix(1700000000, 0))
	s.CloseStruct()
}

func (e *headerEvent) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, allHdr, func(m *smithy.Schema) error {
		switch m {
		case hBool:
			return d.ReadBool(m, &e.b)
		case hByte:
			return d.ReadInt8(m, &e.i8)
		case hShort:
			return d.ReadInt16(m, &e.i16)
		case hInt:
			return d.ReadInt32(m, &e.i32)
		case hLong:
			return d.ReadInt64(m, &e.i64)
		case hStr:
			return d.ReadString(m, &e.s)
		case hBlob:
			return d.ReadBlob(m, &e.blob)
		case hTime:
			return d.ReadTime(m, &e.t)
		}
		return nil
	})
}

type textEv struct{ s string }

func (e *textEv) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(textEvent)
	s.WriteString(textData, e.s)
	s.CloseStruct()
}

func (e *textEv) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, textEvent, func(m *smithy.Schema) error { return d.ReadString(m, &e.s) })
}

type structEvent struct{ name string }

func (e *structEvent) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(structEv)
	s.WriteStruct(structData)
	s.WriteString(evName, e.name)
	s.CloseStruct()
	s.CloseStruct()
}

func (e *structEvent) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, structEv, func(m *smithy.Schema) error {
		return smithy.ReadStruct(d, m, func(f *smithy.Schema) error { return d.ReadString(f, &e.name) })
	})
}

type nopSigner struct{ sig []byte }

func (s nopSigner) SignMessage(_, _ []byte, _ time.Time) ([]byte, error) { return s.sig, nil }

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

func eventCodec() *internaleventstream.Codec {
	return &internaleventstream.Codec{
		Serializer:   func() smithy.ShapeSerializer { return internaljson.NewShapeSerializer() },
		Deserializer: func(p []byte) smithy.ShapeDeserializer { return internaljson.NewShapeDeserializer(p) },
		ContentType:  "application/json",
		ErrorInfo:    func([]byte) (string, string, error) { return "Boom", "it broke", nil },
	}
}

func frame(b *testing.B, payload []byte, kv ...string) []byte {
	var m eventstream.Message
	for i := 0; i < len(kv); i += 2 {
		m.Headers.Set(kv[i], eventstream.StringValue(kv[i+1]))
	}
	m.Payload = payload
	var w bytes.Buffer
	if err := eventstream.NewEncoder().Encode(&w, m); err != nil {
		b.Fatal(err)
	}
	return w.Bytes()
}

func BenchmarkEvent(b *testing.B) {
	c := eventCodec()
	types := &smithy.TypeRegistry{Entries: map[string]*smithy.TypeRegistryEntry{
		"bench#AllHeaders":  smithy.RegistryEntry[headerEvent](allHdr),
		"bench#TextEvent":   smithy.RegistryEntry[textEv](textEvent),
		"bench#StructEvent": smithy.RegistryEntry[structEvent](structEv),
	}}
	var w bytes.Buffer

	read := func(b *testing.B, msg []byte, wantErr bool) {
		r := bytes.NewReader(msg)
		b.ReportAllocs()
		for b.Loop() {
			r.Reset(msg)
			if _, err := c.DeserializeEventMessage(evUnion, types, r); (err != nil) != wantErr {
				b.Fatal(err)
			}
		}
	}

	for _, ev := range []struct {
		name string
		v    smithy.Serializable
	}{
		{"headers", &headerEvent{}},
		{"text", &textEv{"hello there, this is a text event payload"}},
		{"struct", &structEvent{"name"}},
	} {
		variant := evUnion.Member(ev.name)
		b.Run("serialize/"+ev.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				w.Reset()
				if err := c.SerializeEventMessage(evUnion, variant, ev.v, &w); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("deserialize/"+ev.name, func(b *testing.B) {
			w.Reset()
			if err := c.SerializeEventMessage(evUnion, variant, ev.v, &w); err != nil {
				b.Fatal(err)
			}
			read(b, append([]byte(nil), w.Bytes()...), false)
		})
	}
	b.Run("deserialize/exception", func(b *testing.B) {
		read(b, frame(b, []byte(`{}`), ":message-type", "exception", ":exception-type", "nope"), true)
	})
	b.Run("deserialize/error", func(b *testing.B) {
		read(b, frame(b, nil, ":message-type", "error", ":error-code", "Boom", ":error-message", "it broke"), true)
	})
	b.Run("deserialize/unknown", func(b *testing.B) {
		read(b, frame(b, []byte(`{"a":1}`), ":message-type", "event", ":event-type", "later"), false)
	})
	b.Run("serialize/initial", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			w.Reset()
			if err := c.SerializeInitialRequest(evInner, &structEvent{"n"}, &w); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("deserialize/initial", func(b *testing.B) {
		msg := frame(b, []byte(`{"Name":"v"}`), ":message-type", "event", ":event-type", "initial-response")
		r := bytes.NewReader(msg)
		out := deserFunc(func(d smithy.ShapeDeserializer) error {
			var v string
			return smithy.ReadStruct(d, evInner, func(f *smithy.Schema) error { return d.ReadString(f, &v) })
		})
		b.ReportAllocs()
		for b.Loop() {
			r.Reset(msg)
			if err := c.DeserializeInitialResponse(evInner, r, out); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("sign", func(b *testing.B) {
		s := eventstream.NewSigningWriter(nopWriteCloser{io.Discard}, nopSigner{make([]byte, 32)})
		msg := frame(b, make([]byte, 3200), ":message-type", "event", ":event-type", "audio")
		b.ReportAllocs()
		for b.Loop() {
			if _, err := s.Write(msg); err != nil {
				b.Fatal(err)
			}
		}
	})
}
