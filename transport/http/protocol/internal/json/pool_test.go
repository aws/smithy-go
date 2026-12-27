package json

import (
	"testing"

	"github.com/aws/smithy-go/internal/serde/pooltest"
)

func TestSerializerPool(t *testing.T) {
	pooltest.RunSerializer(t, func() pooltest.Serializer { return NewShapeSerializer() })
}

func TestDeserializerPool(t *testing.T) {
	pooltest.RunDeserializer(t,
		func() pooltest.Serializer { return NewShapeSerializer() },
		func(p []byte) pooltest.Deserializer { return NewShapeDeserializer(p) })
}
