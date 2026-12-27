package xml

import (
	"testing"

	"github.com/aws/smithy-go/internal/serde/pooltest"
)

func TestSerializerPool(t *testing.T) {
	pooltest.RunSerializer(t, func() pooltest.Serializer { return NewShapeSerializer() })
}
