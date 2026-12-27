package json

import (
	"bytes"
	stdjson "encoding/json"
	"testing"
)

// shaped like a tool-use input, a common document payload
var benchDoc = map[string]interface{}{
	"location": "Seattle, WA",
	"days":     5,
	"units":    "metric",
	"filters":  []interface{}{"rain", "wind", "uv"},
	"options":  map[string]interface{}{"hourly": true, "precision": 2.5},
}

func BenchmarkDocumentEncode(b *testing.B) {
	e := NewEncoder()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := e.Encode(benchDoc); err != nil {
			b.Fatal(err)
		}
	}
}

// DecodeJSONInterface is what UnmarshalSmithyDocument calls on an already
// parsed response document.
func BenchmarkDocumentDecode(b *testing.B) {
	raw, err := NewEncoder().Encode(benchDoc)
	if err != nil {
		b.Fatal(err)
	}
	var parsed interface{}
	dec := stdjson.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		b.Fatal(err)
	}
	d := NewDecoder()
	b.ReportAllocs()
	for b.Loop() {
		var v map[string]interface{}
		if err := d.DecodeJSONInterface(parsed, &v); err != nil {
			b.Fatal(err)
		}
	}
}

type benchStruct struct {
	Name    string            `document:"name"`
	Count   int               `document:"count"`
	Ratio   float64           `document:"ratio,omitempty"`
	On      bool              `document:"on"`
	Tags    []string          `document:"tags"`
	Options map[string]string `document:"options"`
	Nested  *benchNested      `document:"nested"`
}

type benchNested struct {
	ID    string  `document:"id"`
	Sizes []int64 `document:"sizes"`
}

func newBenchStruct() benchStruct {
	return benchStruct{Name: "resource", Count: 42, Ratio: 0.5, On: true, Tags: []string{"a", "b", "c"},
		Options: map[string]string{"k1": "v1", "k2": "v2"}, Nested: &benchNested{ID: "x-1", Sizes: []int64{1, 2, 3}}}
}

func BenchmarkDocumentEncodeStruct(b *testing.B) {
	e, v := NewEncoder(), newBenchStruct()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := e.Encode(v); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDocumentDecodeStruct(b *testing.B) {
	raw, err := NewEncoder().Encode(newBenchStruct())
	if err != nil {
		b.Fatal(err)
	}
	var parsed interface{}
	dec := stdjson.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&parsed); err != nil {
		b.Fatal(err)
	}
	d := NewDecoder()
	b.ReportAllocs()
	for b.Loop() {
		var v benchStruct
		if err := d.DecodeJSONInterface(parsed, &v); err != nil {
			b.Fatal(err)
		}
	}
}
