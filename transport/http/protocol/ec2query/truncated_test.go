package ec2query

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

var (
	truncList     = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "L"}, smithy.ShapeTypeList, 1)
	truncListItem = truncList.AddMember("member", prelude.String)
	truncOutput   = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "O"}, smithy.ShapeTypeStructure, 1)
	truncItems    = truncOutput.AddMember("items", truncList)
)

type truncated struct{ items []string }

func (o *truncated) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, truncOutput, func(m *smithy.Schema) error {
		return smithy.ReadList(d, truncItems, func() error {
			var v string
			err := d.ReadString(truncListItem, &v)
			o.items = append(o.items, v)
			return err
		})
	})
}

// A response that is cut off must fail, not yield a partial result.
func TestDeserializeResponse_Truncated(t *testing.T) {
	body := `<DescribeResponse><items><item>a</item><item>b</item></items></DescribeResponse>`
	op := smithy.NewOperationSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Describe"}, smithy.ShapeTypeOperation, 0), nil, truncOutput)
	p := New(smithy.NewServiceSchema(smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "S"}, smithy.ShapeTypeService, 0), "1"))

	// past the output's end tag nothing is read, so cut before that
	for n := 1; n < len(body)-len("</DescribeResponse>"); n++ {
		resp := &smithyhttp.Response{Response: &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body[:n]))}}
		if err := p.DeserializeResponse(context.Background(), op, nil, resp, &truncated{}); err == nil {
			t.Errorf("no error for %q", body[:n])
		}
	}
}
