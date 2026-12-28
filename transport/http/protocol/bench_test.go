// Package protocol_test benchmarks request serialization and response
// deserialization through each client protocol, the way generated clients
// drive them.
package protocol_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/middleware"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/aws/smithy-go/transport/http/protocol/awsjson"
	"github.com/aws/smithy-go/transport/http/protocol/awsquery"
	"github.com/aws/smithy-go/transport/http/protocol/restjson1"
	"github.com/aws/smithy-go/transport/http/protocol/restxml"
	"github.com/aws/smithy-go/transport/http/protocol/rpcv2"
)

func id(n string) smithy.ShapeID { return smithy.ShapeID{Namespace: "bench", Name: n} }

type schemas struct {
	tag, tagK, tagV                                *smithy.Schema
	list, strs, attrs                              *smithy.Schema
	item, iName, iCount, iSize, iScore, iOK, iBlob *smithy.Schema
	iCreated, iUpdated, iTags, iLabels, iAttrs     *smithy.Schema
	body, bItems, bNext                            *smithy.Schema
	req, rBucket, rKey, rACL, rMax, rSince, rItems *smithy.Schema
	resp, sETag, sVersion, sModified, sItems       *smithy.Schema
	sNext                                          *smithy.Schema
}

var s = buildSchemas()

func buildSchemas() *schemas {
	s := &schemas{}

	s.tag = smithy.NewSchema(id("Tag"), smithy.ShapeTypeStructure, 2)
	s.tagK = s.tag.AddMember("Key", prelude.String)
	s.tagV = s.tag.AddMember("Value", prelude.String)

	s.list = smithy.NewSchema(id("Tags"), smithy.ShapeTypeList, 1)
	s.list.AddMember("member", s.tag)
	s.strs = smithy.NewSchema(id("Labels"), smithy.ShapeTypeList, 1)
	s.strs.AddMember("member", prelude.String)
	s.attrs = smithy.NewSchema(id("Attrs"), smithy.ShapeTypeMap, 2)
	s.attrs.AddMember("key", prelude.String)
	s.attrs.AddMember("value", prelude.String)

	s.item = smithy.NewSchema(id("Item"), smithy.ShapeTypeStructure, 11)
	s.iName = s.item.AddMember("Name", prelude.String)
	s.iCount = s.item.AddMember("Count", prelude.Integer)
	s.iSize = s.item.AddMember("Size", prelude.Long)
	s.iScore = s.item.AddMember("Score", prelude.Double)
	s.iOK = s.item.AddMember("Enabled", prelude.Boolean)
	s.iBlob = s.item.AddMember("Digest", prelude.Blob)
	s.iCreated = s.item.AddMember("Created", prelude.Timestamp)
	s.iUpdated = s.item.AddMember("Updated", prelude.Timestamp, &traits.TimestampFormat{Format: "date-time"})
	s.iTags = s.item.AddMember("Tags", s.list)
	s.iLabels = s.item.AddMember("Labels", s.strs)
	s.iAttrs = s.item.AddMember("Attributes", s.attrs)

	items := smithy.NewSchema(id("Items"), smithy.ShapeTypeList, 1)
	items.AddMember("member", s.item)

	s.body = smithy.NewSchema(id("Body"), smithy.ShapeTypeStructure, 2)
	s.bItems = s.body.AddMember("Items", items)
	s.bNext = s.body.AddMember("NextToken", prelude.String)

	s.req = smithy.NewSchema(id("PutInput"), smithy.ShapeTypeStructure, 6)
	s.rBucket = s.req.AddMember("Bucket", prelude.String, &traits.HTTPLabel{})
	s.rKey = s.req.AddMember("Key", prelude.String, &traits.HTTPLabel{})
	s.rACL = s.req.AddMember("ACL", prelude.String, &traits.HTTPHeader{Name: "x-amz-acl"})
	s.rMax = s.req.AddMember("MaxKeys", prelude.Integer, &traits.HTTPQuery{Name: "max-keys"})
	s.rSince = s.req.AddMember("Since", prelude.Timestamp, &traits.HTTPHeader{Name: "if-modified-since"})
	s.rItems = s.req.AddMember("Items", items)

	s.resp = smithy.NewSchema(id("PutOutput"), smithy.ShapeTypeStructure, 5)
	s.sETag = s.resp.AddMember("ETag", prelude.String, &traits.HTTPHeader{Name: "etag"})
	s.sVersion = s.resp.AddMember("VersionId", prelude.String, &traits.HTTPHeader{Name: "x-amz-version-id"})
	s.sModified = s.resp.AddMember("LastModified", prelude.Timestamp, &traits.HTTPHeader{Name: "last-modified"})
	s.sItems = s.resp.AddMember("Items", items)
	s.sNext = s.resp.AddMember("NextToken", prelude.String)
	return s
}

type tag struct{ k, v string }

type item struct {
	name    string
	count   int32
	size    int64
	score   float64
	ok      bool
	blob    []byte
	created time.Time
	updated time.Time
	tags    []tag
	labels  []string
	attrs   map[string]string
}

func (v *item) serializeMembers(ss smithy.ShapeSerializer) {
	ss.WriteString(s.iName, v.name)
	ss.WriteInt32(s.iCount, v.count)
	ss.WriteInt64(s.iSize, v.size)
	ss.WriteFloat64(s.iScore, v.score)
	ss.WriteBool(s.iOK, v.ok)
	ss.WriteBlob(s.iBlob, v.blob)
	ss.WriteTime(s.iCreated, v.created)
	ss.WriteTime(s.iUpdated, v.updated)
	ss.WriteList(s.iTags)
	for _, t := range v.tags {
		ss.WriteStruct(s.iTags.ListMember())
		ss.WriteString(s.tagK, t.k)
		ss.WriteString(s.tagV, t.v)
		ss.CloseStruct()
	}
	ss.CloseList()
	ss.WriteList(s.iLabels)
	for _, l := range v.labels {
		ss.WriteString(s.iLabels.ListMember(), l)
	}
	ss.CloseList()
	ss.WriteMap(s.iAttrs)
	for k, val := range v.attrs {
		ss.WriteKey(s.iAttrs.MapKey(), k)
		ss.WriteString(s.iAttrs.MapValue(), val)
	}
	ss.CloseMap()
}

func (v *item) deserialize(d smithy.ShapeDeserializer, schema *smithy.Schema) error {
	return smithy.ReadStruct(d, schema, func(m *smithy.Schema) error {
		switch m {
		case s.iName:
			return d.ReadString(m, &v.name)
		case s.iCount:
			return d.ReadInt32(m, &v.count)
		case s.iSize:
			return d.ReadInt64(m, &v.size)
		case s.iScore:
			return d.ReadFloat64(m, &v.score)
		case s.iOK:
			return d.ReadBool(m, &v.ok)
		case s.iBlob:
			return d.ReadBlob(m, &v.blob)
		case s.iCreated:
			return d.ReadTime(m, &v.created)
		case s.iUpdated:
			return d.ReadTime(m, &v.updated)
		case s.iTags:
			return smithy.ReadList(d, m, func() error {
				var t tag
				err := smithy.ReadStruct(d, m.ListMember(), func(mm *smithy.Schema) error {
					switch mm {
					case s.tagK:
						return d.ReadString(mm, &t.k)
					case s.tagV:
						return d.ReadString(mm, &t.v)
					}
					return nil
				})
				v.tags = append(v.tags, t)
				return err
			})
		case s.iLabels:
			return smithy.ReadList(d, m, func() error {
				var l string
				err := d.ReadString(m.ListMember(), &l)
				v.labels = append(v.labels, l)
				return err
			})
		case s.iAttrs:
			v.attrs = map[string]string{}
			return smithy.ReadMap(d, m, func(k string) error {
				var val string
				err := d.ReadString(m.MapValue(), &val)
				v.attrs[k] = val
				return err
			})
		}
		return nil
	})
}

func newItems(n int) []item {
	items := make([]item, n)
	ts := time.Date(2026, 3, 4, 5, 6, 7, 123000000, time.UTC)
	for i := range items {
		items[i] = item{
			name:    "item-" + strconv.Itoa(i) + " with a reasonably long name",
			count:   int32(i * 7),
			size:    int64(i) * 1_000_003,
			score:   float64(i) * 1.5,
			ok:      i%2 == 0,
			blob:    bytes.Repeat([]byte{byte(i)}, 32),
			created: ts,
			updated: ts,
			tags:    []tag{{"env", "prod"}, {"team", "storage & <compute>"}},
			labels:  []string{"alpha", "beta", "gamma"},
			attrs:   map[string]string{"color": "blue", "shape": "round"},
		}
	}
	return items
}

func writeItems(ss smithy.ShapeSerializer, schema *smithy.Schema, items []item) {
	ss.WriteList(schema)
	for i := range items {
		ss.WriteStruct(schema.ListMember())
		items[i].serializeMembers(ss)
		ss.CloseStruct()
	}
	ss.CloseList()
}

func readItems(d smithy.ShapeDeserializer, schema *smithy.Schema, out *[]item) error {
	return smithy.ReadList(d, schema, func() error {
		var it item
		err := it.deserialize(d, schema.ListMember())
		*out = append(*out, it)
		return err
	})
}

// RPC-style body
type body struct{ items []item }

func (v *body) Serialize(ss smithy.ShapeSerializer) {
	ss.WriteStruct(s.body)
	writeItems(ss, s.bItems, v.items)
	ss.WriteString(s.bNext, "eyJrZXkiOiJ2YWx1ZSJ9")
	ss.CloseStruct()
}

func (v *body) Deserialize(d smithy.ShapeDeserializer) error {
	var next string
	return smithy.ReadStruct(d, s.body, func(m *smithy.Schema) error {
		switch m {
		case s.bItems:
			return readItems(d, m, &v.items)
		case s.bNext:
			return d.ReadString(m, &next)
		}
		return nil
	})
}

// REST-style input and output with HTTP bindings
type restInput struct{ items []item }

func (v *restInput) Serialize(ss smithy.ShapeSerializer) {
	ss.WriteStruct(s.req)
	ss.WriteString(s.rBucket, "my-bucket")
	ss.WriteString(s.rKey, "path/to/some object (1).txt")
	ss.WriteString(s.rACL, "private")
	ss.WriteInt32(s.rMax, 1000)
	ss.WriteTime(s.rSince, time.Unix(1700000000, 0))
	writeItems(ss, s.rItems, v.items)
	ss.CloseStruct()
}

type restOutput struct {
	etag, version, next string
	modified            time.Time
	items               []item
}

func (v *restOutput) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, s.resp, func(m *smithy.Schema) error {
		switch m {
		case s.sETag:
			return d.ReadString(m, &v.etag)
		case s.sVersion:
			return d.ReadString(m, &v.version)
		case s.sModified:
			return d.ReadTime(m, &v.modified)
		case s.sItems:
			return readItems(d, m, &v.items)
		case s.sNext:
			return d.ReadString(m, &v.next)
		}
		return nil
	})
}

type protocol interface {
	SerializeRequest(context.Context, *smithy.OperationSchema, smithy.Serializable, *smithyhttp.Request) error
	DeserializeResponse(context.Context, *smithy.OperationSchema, *smithy.TypeRegistry, *smithyhttp.Response, smithy.Deserializable) error
}

var service = smithy.NewServiceSchema(smithy.NewSchema(id("Service"), smithy.ShapeTypeService, 0), "1")

var sizes = []int{1, 100}

type benchCase struct {
	name string
	p    protocol
	op   *smithy.OperationSchema
	rest bool
}

func cases() []benchCase {
	rpcOp := smithy.NewOperationSchema(
		smithy.NewSchema(id("Put"), smithy.ShapeTypeOperation, 0), s.body, s.body)
	restOp := smithy.NewOperationSchema(
		smithy.NewSchema(id("Put"), smithy.ShapeTypeOperation, 0,
			&traits.HTTP{Method: "PUT", URI: "/{Bucket}/{Key+}?x-id=Put"}), s.req, s.resp)
	return []benchCase{
		{"awsJson", awsjson.New10(service), rpcOp, false},
		{"rpcv2Json", rpcv2.NewJSON(service), rpcOp, false},
		{"rpcv2Cbor", rpcv2.NewCBOR(service), rpcOp, false},
		{"awsQuery", awsquery.New(service), rpcOp, false},
		{"restJson1", restjson1.New(service), restOp, true},
		{"restXml", restxml.New(service), restOp, true},
	}
}

func newRequest() *smithyhttp.Request {
	r := smithyhttp.NewStackRequest().(*smithyhttp.Request)
	r.URL = &url.URL{Scheme: "https", Host: "example.com"}
	r.Header.Set("User-Agent", "bench")
	return r
}

func BenchmarkSerializeRequest(b *testing.B) {
	ctx := middleware.WithStackValue(context.Background(), "k", "v")
	for _, c := range cases() {
		for _, n := range sizes {
			b.Run(c.name+"/items="+strconv.Itoa(n), func(b *testing.B) {
				var in smithy.Serializable = &body{newItems(n)}
				if c.rest {
					in = &restInput{newItems(n)}
				}
				b.ReportAllocs()
				for b.Loop() {
					if err := c.p.SerializeRequest(ctx, c.op, in, newRequest()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// responsePayload produces a response body for a protocol by serializing the
// expected output and, where needed, adding the protocol's wrapper.
func responsePayload(b testing.TB, c benchCase, n int) []byte {
	var in smithy.Serializable = &body{newItems(n)}
	p := c.p
	if c.name == "awsQuery" {
		// awsQuery responds with XML, which restXml can produce
		p = restxml.New(service)
	}
	op := c.op
	if c.rest || c.name == "awsQuery" {
		op = smithy.NewOperationSchema(
			smithy.NewSchema(id("Put"), smithy.ShapeTypeOperation, 0,
				&traits.HTTP{Method: "PUT", URI: "/"}), s.body, s.body)
	}
	r := newRequest()
	if err := p.SerializeRequest(context.Background(), op, in, r); err != nil {
		b.Fatal(err)
	}
	payload, err := io.ReadAll(r.GetStream())
	if err != nil {
		b.Fatal(err)
	}
	if c.name == "awsQuery" {
		payload = bytes.Replace(payload, []byte("<Body>"), []byte("<PutResponse><PutResult>"), 1)
		payload = bytes.Replace(payload, []byte("</Body>"), []byte("</PutResult></PutResponse>"), 1)
	}
	return payload
}

func BenchmarkDeserializeResponse(b *testing.B) {
	types := &smithy.TypeRegistry{}
	for _, c := range cases() {
		for _, n := range sizes {
			b.Run(c.name+"/items="+strconv.Itoa(n), func(b *testing.B) {
				payload := responsePayload(b, c, n)
				header := http.Header{
					"Etag":             {`"d41d8cd98f00b204e9800998ecf8427e"`},
					"X-Amz-Version-Id": {"3sL4kqtJlcpXroDTDmJ+rmSpXd3dIbrHY"},
					"Last-Modified":    {"Wed, 04 Mar 2026 05:06:07 GMT"},
					"Content-Type":     {"application/octet-stream"},
				}
				b.SetBytes(int64(len(payload)))
				b.ReportAllocs()
				for b.Loop() {
					resp := &smithyhttp.Response{Response: &http.Response{
						StatusCode:    200,
						Header:        header,
						ContentLength: int64(len(payload)),
						Body:          io.NopCloser(bytes.NewReader(payload)),
					}}
					var out smithy.Deserializable
					var got *[]item
					if c.rest {
						o := &restOutput{}
						out, got = o, &o.items
					} else {
						o := &body{}
						out, got = o, &o.items
					}
					if err := c.p.DeserializeResponse(context.Background(), c.op, types, resp, out); err != nil {
						b.Fatal(err)
					}
					if len(*got) != n || (*got)[0].name == "" || len((*got)[0].attrs) != 2 {
						b.Fatalf("bad output: %d items", len(*got))
					}
				}
			})
		}
	}
}
