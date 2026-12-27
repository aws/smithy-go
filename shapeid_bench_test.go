package smithy_test

import (
	"testing"

	"github.com/aws/smithy-go"
)

func BenchmarkShapeIDString(b *testing.B) {
	id := smithy.ShapeID{Namespace: "com.amazonaws.bedrockruntime", Name: "ContentBlockDeltaEvent"}
	b.ReportAllocs()
	for b.Loop() {
		_ = id.String()
	}
}
