package xml

import (
	stdxml "encoding/xml"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
)

var (
	fuzzShape = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "S"}, smithy.ShapeTypeStructure, 1)
	fuzzValue = fuzzShape.AddMember("v", prelude.String)
)

// FuzzStringRoundTrip checks that what ShapeSerializer writes for a string is
// read back by ShapeDeserializer the way encoding/xml reads it.
func FuzzStringRoundTrip(f *testing.F) {
	for _, s := range []string{"", "a", "<&>\"'", "]]>", "\r\n\t", "é\U0001F600", "\x00\xff"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		s := NewShapeSerializer()
		s.WriteStruct(fuzzShape)
		s.WriteString(fuzzValue, in)
		s.CloseStruct()
		out := s.Bytes()

		compareWithStdlib(t, out)

		d := NewShapeDeserializer(out)
		var got string
		if err := smithy.ReadStruct(d, fuzzShape, func(m *smithy.Schema) error {
			return d.ReadString(m, &got)
		}); err != nil {
			t.Fatalf("read %q: %v", out, err)
		}

		var want struct {
			V string `xml:"v"`
		}
		if err := stdxml.Unmarshal(out, &want); err != nil {
			t.Fatalf("stdlib read %q: %v", out, err)
		}
		if got != want.V {
			t.Errorf("read %q: got %q, want %q", out, got, want.V)
		}
	})
}
