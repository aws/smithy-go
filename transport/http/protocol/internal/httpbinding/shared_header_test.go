package httpbinding

import (
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
)

// Middleware may put the same value slice in the headers of many requests, so
// binding a member to such a header must not write into it.
func TestSerializeDoesNotWriteSharedHeaderValues(t *testing.T) {
	id := func(n string) smithy.ShapeID { return smithy.ShapeID{Namespace: "test", Name: n} }

	list := smithy.NewSchema(id("List"), smithy.ShapeTypeList, 1)
	list.AddMember("member", prelude.String)

	in := smithy.NewSchema(id("Input"), smithy.ShapeTypeStructure, 2)
	set := in.AddMember("Set", prelude.String, &traits.HTTPHeader{Name: "X-Set"})
	add := in.AddMember("Add", list, &traits.HTTPHeader{Name: "X-Add"})
	op := smithy.NewSchema(id("Op"), smithy.ShapeTypeOperation, 0, &traits.HTTP{Method: "PUT", URI: "/"})

	sharedSet := []string{"shared"}
	sharedAdd := make([]string, 1, 4)
	sharedAdd[0] = "shared"

	req := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	req.URL = &url.URL{}
	req.Header["X-Set"] = sharedSet
	req.Header["X-Add"] = sharedAdd

	body := internaljson.NewShapeSerializer()
	defer body.Close()
	s, err := NewShapeSerializer(op, req, body)
	if err != nil {
		t.Fatal(err)
	}
	s.WriteStruct(in)
	s.WriteString(set, "bound")
	s.WriteList(add)
	s.WriteString(add.ListMember(), "bound")
	s.CloseList()
	s.CloseStruct()
	if err := s.Build(nil, "application/json"); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(sharedSet, []string{"shared"}) {
		t.Errorf("shared Set value was written: %v", sharedSet)
	}
	if got := sharedAdd[:cap(sharedAdd)]; !reflect.DeepEqual(got, []string{"shared", "", "", ""}) {
		t.Errorf("shared Add backing array was written: %q", got)
	}
	want := http.Header{"X-Set": {"bound"}, "X-Add": {"shared", "bound"}}
	if !reflect.DeepEqual(req.Header, want) {
		t.Errorf("got headers %v, want %v", req.Header, want)
	}
}
