package httpbinding

import (
	"net/http"
	"reflect"
	"testing"

	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

func TestReleaseShapeDeserializerResetsState(t *testing.T) {
	out, _ := nestedSchemas()
	payload := []byte(`{"str":"foo"}`)
	resp := &http.Response{Header: http.Header{"Etag": []string{"x"}}}

	d := NewShapeDeserializer(resp, internaljson.NewShapeDeserializer(payload), payload)
	var v nested
	if err := deserializeNested(d, out, &v); err != nil {
		t.Fatal(err)
	}
	bindings := d.bindings
	ReleaseShapeDeserializer(d)

	if len(d.bindings) != 0 || cap(d.bindings) != cap(bindings) {
		t.Errorf("bindings: expect len 0 cap %d, got len %d cap %d", cap(bindings), len(d.bindings), cap(d.bindings))
	}
	d.bindings = nil
	if !reflect.DeepEqual(*d, ShapeDeserializer{}) {
		t.Errorf("expect zero state after release, got %+v", *d)
	}
	if v.Str != "foo" || v.ETag != "x" {
		t.Errorf("values read before release changed: %+v", v)
	}
}

// A pooled deserializer must not carry bindings from a previous response into
// one that doesn't set them.
func TestPooledShapeDeserializerReuse(t *testing.T) {
	out, _ := nestedSchemas()
	for i := 0; i < 100; i++ {
		header := http.Header{}
		payload := []byte(`{"str":"b"}`)
		expect := nested{Str: "b"}
		if i%2 == 0 {
			header.Set("Etag", "a")
			payload = []byte(`{"int":1}`)
			expect = nested{Int: 1, ETag: "a"}
		}

		d := NewShapeDeserializer(&http.Response{Header: header}, internaljson.NewShapeDeserializer(payload), payload)
		var v nested
		if err := deserializeNested(d, out, &v); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
		ReleaseShapeDeserializer(d)
		if !reflect.DeepEqual(v, expect) {
			t.Fatalf("%d: expect %+v, got %+v", i, expect, v)
		}
	}
}

func BenchmarkShapeDeserializerHeaders(b *testing.B) {
	out, _ := nestedSchemas()
	payload := []byte(`{"str":"foo"}`)
	resp := &http.Response{Header: http.Header{"Etag": []string{"x"}}}
	b.ReportAllocs()
	for b.Loop() {
		body := internaljson.NewShapeDeserializer(payload)
		d := NewShapeDeserializer(resp, body, payload)
		var v nested
		if err := deserializeNested(d, out, &v); err != nil {
			b.Fatal(err)
		}
		ReleaseShapeDeserializer(d)
		body.Close()
	}
}
