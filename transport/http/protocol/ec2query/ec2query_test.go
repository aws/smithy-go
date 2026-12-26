package ec2query

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	internalxml "github.com/aws/smithy-go/transport/http/protocol/internal/xml"
)

var (
	testService = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Service"}, smithy.ShapeTypeService, 0)
	testOp      = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "DescribeThings"}, smithy.ShapeTypeOperation, 0)

	testThing      = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Thing"}, smithy.ShapeTypeStructure, 2)
	testThingID    = testThing.AddMember("Id", prelude.String, &traits.XMLName{Name: "id"})
	testThingCount = testThing.AddMember("Count", prelude.Integer, &traits.XMLName{Name: "count"})

	testThings     = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "Things"}, smithy.ShapeTypeList, 1)
	testThingsItem = testThings.AddMember("member", testThing, &traits.XMLName{Name: "item"})

	testOutput          = smithy.NewSchema(smithy.ShapeID{Namespace: "test", Name: "DescribeThingsOutput"}, smithy.ShapeTypeStructure, 2)
	testOutputThings    = testOutput.AddMember("Things", testThings, &traits.XMLName{Name: "thingSet"})
	testOutputNextToken = testOutput.AddMember("NextToken", prelude.String, &traits.XMLName{Name: "nextToken"})
)

type thing struct {
	ID    string
	Count int32
}

type describeThingsOutput struct {
	Things    []thing
	NextToken string
}

func (o *describeThingsOutput) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, testOutput, func(m *smithy.Schema) error {
		switch m {
		case testOutputThings:
			return smithy.ReadList(d, m, func() error {
				var v thing
				if err := v.Deserialize(d); err != nil {
					return err
				}
				o.Things = append(o.Things, v)
				return nil
			})
		case testOutputNextToken:
			return d.ReadString(m, &o.NextToken)
		}
		return nil
	})
}

func (t *thing) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, testThingsItem, func(m *smithy.Schema) error {
		switch m {
		case testThingID:
			return d.ReadString(m, &t.ID)
		case testThingCount:
			return d.ReadInt32(m, &t.Count)
		}
		return nil
	})
}

func deserializeThings(p *Protocol, body string) (*describeThingsOutput, error) {
	resp := &smithyhttp.Response{Response: &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}}
	out := &describeThingsOutput{}
	err := p.DeserializeResponse(context.Background(), smithy.NewOperationSchema(testOp, nil, testOutput), nil, resp, out)
	return out, err
}

func TestDeserializeResponse(t *testing.T) {
	want := describeThingsOutput{Things: []thing{{"a", 1}, {"b", 2}}, NextToken: "next"}

	for name, tt := range map[string]struct {
		body string
		want describeThingsOutput
	}{
		"compact": {
			body: `<?xml version="1.0" encoding="UTF-8"?><DescribeThingsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><requestId>r</requestId><thingSet><item><id>a</id><count>1</count></item><item><id>b</id><count>2</count></item></thingSet><nextToken>next</nextToken></DescribeThingsResponse>`,
			want: want,
		},
		"indented, with comments and CDATA": {
			body: `<?xml version="1.0" encoding="UTF-8"?>
<!-- before -->
<DescribeThingsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/">
    <requestId>r</requestId>
    <thingSet>
        <!-- between -->
        <item><id>a</id><count>1</count></item>
        <item>
            <id><![CDATA[b]]></id>
            <count>2</count>
        </item>
    </thingSet>
    <nextToken>ne<!-- within -->xt</nextToken>
</DescribeThingsResponse>`,
			want: want,
		},
		"namespace prefix": {
			body: `<e:DescribeThingsResponse xmlns:e="urn:e"><e:thingSet><e:item><e:id>a</e:id><e:count>1</e:count></e:item><e:item><e:id>b</e:id><e:count>2</e:count></e:item></e:thingSet><e:nextToken>next</e:nextToken></e:DescribeThingsResponse>`,
			want: want,
		},
		"wrapped, after an unknown element": {
			body: `<Wrapper><Other><nextToken>wrong</nextToken></Other><DescribeThingsResponse><thingSet><item><id>a</id><count>1</count></item><item><id>b</id><count>2</count></item></thingSet><nextToken>next</nextToken></DescribeThingsResponse></Wrapper>`,
			want: want,
		},
		"nested element with the same name": {
			body: `<DescribeThingsResponse><DescribeThingsResponse><nextToken>wrong</nextToken></DescribeThingsResponse><nextToken>next</nextToken></DescribeThingsResponse>`,
			want: describeThingsOutput{NextToken: "next"},
		},
		"empty element": {body: `<DescribeThingsResponse/>`},
		"empty body":    {body: ``},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := deserializeThings(New(smithy.NewServiceSchema(testService, "2016-11-15")), tt.body)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(*got, tt.want) {
				t.Errorf("got %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestDeserializeResponse_Error(t *testing.T) {
	isSyntaxError := func(err error) bool {
		var serr *xml.SyntaxError
		return errors.As(err, &serr)
	}

	for name, tt := range map[string]struct {
		body string
		is   func(error) bool
	}{
		"cut off in a list item": {
			body: `<DescribeThingsResponse><thingSet><item><id>a</id><count>1</count></item><item><id>b</`,
			is:   isSyntaxError,
		},
		"cut off between list items": {
			body: `<DescribeThingsResponse><thingSet><item><id>a</id><count>1</count></item>`,
			is:   isSyntaxError,
		},
		"cut off before the output element": {
			body: `<?xml version="1.0" encoding="UTF-8"?><Descr`,
			is:   isSyntaxError,
		},
		"no output element": {
			body: `<html><body>hello</body></html>`,
			is:   func(err error) bool { return errors.Is(err, io.EOF) },
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := deserializeThings(New(smithy.NewServiceSchema(testService, "2016-11-15")), tt.body)
			var derr *smithy.DeserializationError
			if !errors.As(err, &derr) || !tt.is(err) {
				t.Errorf("unexpected error %T: %v", err, err)
			}
		})
	}
}

// The payload must be parsed once. Copying the output element out of it first
// about doubles the allocations of a large response.
func TestDeserializeResponse_ParsesOnce(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<DescribeThingsResponse xmlns="http://ec2.amazonaws.com/doc/2016-11-15/"><thingSet>`)
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&sb, `<item><id>i-%d</id><count>%d</count></item>`, i, i)
	}
	sb.WriteString(`</thingSet></DescribeThingsResponse>`)
	body := sb.String()

	once := testing.AllocsPerRun(5, func() {
		var out describeThingsOutput
		if err := out.Deserialize(internalxml.NewShapeDeserializer([]byte(body))); err != nil {
			t.Fatal(err)
		}
	})

	p := New(smithy.NewServiceSchema(testService, "2016-11-15"))
	got := testing.AllocsPerRun(5, func() {
		if _, err := deserializeThings(p, body); err != nil {
			t.Fatal(err)
		}
	})

	if got > once*1.5 {
		t.Errorf("DeserializeResponse made %v allocations, parsing the payload once takes %v", got, once)
	}
}
