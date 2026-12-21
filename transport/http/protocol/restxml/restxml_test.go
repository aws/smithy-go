package restxml

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

type objectInput struct {
	schema      *smithy.Schema
	bucket, key string
}

func (i objectInput) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(i.schema)
	s.WriteString(i.schema.Member("Bucket"), i.bucket)
	s.WriteString(i.schema.Member("Key"), i.key)
	s.CloseStruct()
}

// An empty S3 object key must fail serialization instead of sending
// "GET /bucket/", which S3 treats as ListObjects.
func TestSerializeRequest_EmptyLabel(t *testing.T) {
	svc := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Service"}, smithy.ShapeTypeService, 0)
	op := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "GetObject"}, smithy.ShapeTypeOperation, 0,
		&traits.HTTP{Method: "GET", URI: "/{Bucket}/{Key+}?x-id=GetObject"})
	in := smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "GetObjectInput"}, smithy.ShapeTypeStructure, 2)
	in.AddMember("Bucket", prelude.String, &traits.HTTPLabel{})
	in.AddMember("Key", prelude.String, &traits.HTTPLabel{})

	p := New(smithy.NewServiceSchema(svc, "2006-03-01"))
	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	err := p.SerializeRequest(context.Background(), smithy.NewOperationSchema(op, in, nil),
		objectInput{schema: in, bucket: "bucket", key: ""}, req)

	var serr *smithy.SerializationError
	if !errors.As(err, &serr) {
		t.Fatalf("expected *smithy.SerializationError, got %T: %v", err, err)
	}
	if got, want := serr.Err.Error(), "input member Key must not be empty"; got != want {
		t.Errorf("error: got %q, want %q", got, want)
	}
}
