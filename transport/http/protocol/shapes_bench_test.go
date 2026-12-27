package protocol_test

import (
	"bytes"
	"context"
	"io"
	"math/big"
	"net/http"
	"testing"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	internaleventstream "github.com/aws/smithy-go/internal/eventstream"
	"github.com/aws/smithy-go/prelude"
	"github.com/aws/smithy-go/traits"
	smithyhttp "github.com/aws/smithy-go/transport/http"
	"github.com/aws/smithy-go/transport/http/protocol/awsjson"
	"github.com/aws/smithy-go/transport/http/protocol/awsquery"
	"github.com/aws/smithy-go/transport/http/protocol/ec2query"
	internaljson "github.com/aws/smithy-go/transport/http/protocol/internal/json"
	"github.com/aws/smithy-go/transport/http/protocol/restjson1"
	"github.com/aws/smithy-go/transport/http/protocol/restxml"
	"github.com/aws/smithy-go/transport/http/protocol/rpcv2"
)

// ---- HTTP bindings beyond single string headers ----

var bindSchema = smithy.NewSchema(id("Bindings"), smithy.ShapeTypeStructure, 8)

var (
	bindStrs  = smithy.NewSchema(id("BindStrs"), smithy.ShapeTypeList, 1)
	bindStr   = bindStrs.AddMember("member", prelude.String)
	bindTimes = smithy.NewSchema(id("BindTimes"), smithy.ShapeTypeList, 1)
	bindTime  = bindTimes.AddMember("member", prelude.Timestamp)
	bindMap   = smithy.NewSchema(id("BindMap"), smithy.ShapeTypeMap, 2)
	bindKey   = bindMap.AddMember("key", prelude.String)
	bindVal   = bindMap.AddMember("value", prelude.String)

	bList  = bindSchema.AddMember("List", bindStrs, &traits.HTTPHeader{Name: "x-amz-list"})
	bDates = bindSchema.AddMember("Dates", bindTimes, &traits.HTTPHeader{Name: "x-amz-dates"})
	bMeta  = bindSchema.AddMember("Metadata", bindMap, &traits.HTTPPrefixHeaders{Prefix: "x-amz-meta-"})
	bSize  = bindSchema.AddMember("Size", prelude.Long, &traits.HTTPHeader{Name: "x-amz-size"})
	bFlag  = bindSchema.AddMember("Flag", prelude.Boolean, &traits.HTTPHeader{Name: "x-amz-flag"})
	bRatio = bindSchema.AddMember("Ratio", prelude.Double, &traits.HTTPHeader{Name: "x-amz-ratio"})
)

var bindInput = smithy.NewSchema(id("BindInput"), smithy.ShapeTypeStructure, 8)

var (
	iID     = bindInput.AddMember("Id", prelude.Long, &traits.HTTPLabel{})
	iList   = bindInput.AddMember("List", bindStrs, &traits.HTTPHeader{Name: "x-amz-list"})
	iMeta   = bindInput.AddMember("Metadata", bindMap, &traits.HTTPPrefixHeaders{Prefix: "x-amz-meta-"})
	iTags   = bindInput.AddMember("Tags", bindStrs, &traits.HTTPQuery{Name: "tag"})
	iParams = bindInput.AddMember("Params", bindMap, &traits.HTTPQueryParams{})
	iLimit  = bindInput.AddMember("Limit", prelude.Integer, &traits.HTTPQuery{Name: "limit"})
)

type bindIn struct{}

func (bindIn) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(bindInput)
	s.WriteInt64(iID, 1234567890)
	s.WriteList(iList)
	for _, v := range []string{"alpha", "beta,gamma", "delta"} {
		s.WriteString(bindStr, v)
	}
	s.CloseList()
	s.WriteMap(iMeta)
	for _, k := range []string{"owner", "team", "stage", "trace"} {
		s.WriteKey(bindKey, k)
		s.WriteString(bindVal, "value")
	}
	s.CloseMap()
	s.WriteList(iTags)
	for _, v := range []string{"red", "green", "blue"} {
		s.WriteString(bindStr, v)
	}
	s.CloseList()
	s.WriteMap(iParams)
	for _, k := range []string{"a", "b"} {
		s.WriteKey(bindKey, k)
		s.WriteString(bindVal, "value")
	}
	s.CloseMap()
	s.WriteInt32(iLimit, 100)
	s.CloseStruct()
}

type bindOut struct {
	list  []string
	dates []time.Time
	meta  map[string]string
	size  int64
	flag  bool
	ratio float64
}

func (v *bindOut) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, bindSchema, func(m *smithy.Schema) error {
		switch m {
		case bList:
			return smithy.ReadList(d, m, func() error {
				var s string
				err := d.ReadString(bindStr, &s)
				v.list = append(v.list, s)
				return err
			})
		case bDates:
			return smithy.ReadList(d, m, func() error {
				var t time.Time
				err := d.ReadTime(bindTime, &t)
				v.dates = append(v.dates, t)
				return err
			})
		case bMeta:
			v.meta = map[string]string{}
			return smithy.ReadMap(d, m, func(k string) error {
				var s string
				err := d.ReadString(bindVal, &s)
				v.meta[k] = s
				return err
			})
		case bSize:
			return d.ReadInt64(m, &v.size)
		case bFlag:
			return d.ReadBool(m, &v.flag)
		case bRatio:
			return d.ReadFloat64(m, &v.ratio)
		}
		return nil
	})
}

func bindOp() *smithy.OperationSchema {
	return smithy.NewOperationSchema(smithy.NewSchema(id("Bind"), smithy.ShapeTypeOperation, 0,
		&traits.HTTP{Method: "GET", URI: "/things/{Id}"}), bindInput, bindSchema)
}

func BenchmarkSerializeBindings(b *testing.B) {
	p, op := restjson1.New(service), bindOp()
	b.ReportAllocs()
	for b.Loop() {
		if err := p.SerializeRequest(context.Background(), op, bindIn{}, newRequest()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDeserializeBindings(b *testing.B) {
	p, op, types := restjson1.New(service), bindOp(), &smithy.TypeRegistry{}
	header := http.Header{}
	for k, v := range map[string]string{
		"X-Amz-List":  `alpha, "beta,gamma", delta`,
		"X-Amz-Dates": "Wed, 04 Mar 2026 05:06:07 GMT, Thu, 05 Mar 2026 05:06:07 GMT",
		"X-Amz-Size":  "1234567890", "X-Amz-Flag": "true", "X-Amz-Ratio": "0.75",
		"X-Amz-Meta-Owner": "v", "X-Amz-Meta-Team": "v", "X-Amz-Meta-Stage": "v", "X-Amz-Meta-Trace": "v",
		"Content-Type": "application/json", "X-Amzn-Requestid": "abc",
	} {
		header.Set(k, v)
	}
	b.ReportAllocs()
	for b.Loop() {
		out := &bindOut{}
		if err := p.DeserializeResponse(context.Background(), op, types, response(200, header, nil), out); err != nil {
			b.Fatal(err)
		}
		if len(out.list) != 3 || len(out.meta) != 4 || len(out.dates) != 2 {
			b.Fatalf("bad output %+v", out)
		}
	}
}

func response(status int, header http.Header, body []byte) *smithyhttp.Response {
	return &smithyhttp.Response{Response: &http.Response{
		StatusCode:    status,
		Header:        header,
		ContentLength: int64(len(body)),
		Body:          io.NopCloser(bytes.NewReader(body)),
	}}
}

// ---- scalar kinds the item benchmarks do not use: unions, nils, big numbers ----

var (
	choice   = smithy.NewSchema(id("Choice"), smithy.ShapeTypeUnion, 2)
	cText    = choice.AddMember("Text", prelude.String)
	cNum     = choice.AddMember("Num", prelude.Integer)
	choices  = smithy.NewSchema(id("Choices"), smithy.ShapeTypeList, 1)
	chMember = choices.AddMember("member", choice)

	odd    = smithy.NewSchema(id("Odd"), smithy.ShapeTypeStructure, 6)
	oList  = odd.AddMember("Choices", choices)
	oByte  = odd.AddMember("Byte", prelude.Byte)
	oShort = odd.AddMember("Short", prelude.Short)
	oFloat = odd.AddMember("Float", prelude.Float)
	oInt   = odd.AddMember("Big", prelude.BigInteger)
	oDec   = odd.AddMember("Decimal", prelude.BigDecimal)
)

type oddValue struct {
	texts int
	big   *big.Int
	dec   *smithy.BigDecimal
}

func (v *oddValue) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(odd)
	s.WriteList(oList)
	for i := range 20 {
		if i%2 == 0 {
			s.WriteUnion(chMember, cText)
			s.WriteString(cText, "hello")
		} else {
			s.WriteUnion(chMember, cNum)
			s.WriteInt32(cNum, 7)
		}
		s.CloseUnion()
	}
	s.CloseList()
	s.WriteInt8(oByte, 3)
	s.WriteInt16(oShort, 300)
	s.WriteFloat32(oFloat, 1.5)
	s.WriteBigInt(oInt, v.big)
	s.WriteBigDecimal(oDec, v.dec)
	s.CloseStruct()
}

func (v *oddValue) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, odd, func(m *smithy.Schema) error {
		switch m {
		case oList:
			return smithy.ReadList(d, m, func() error {
				return smithy.ReadUnion(d, chMember, func(c *smithy.Schema) error {
					v.texts++
					if c == cText {
						var s string
						return d.ReadString(c, &s)
					}
					var n int32
					return d.ReadInt32(c, &n)
				})
			})
		case oByte:
			var n int8
			return d.ReadInt8(m, &n)
		case oShort:
			var n int16
			return d.ReadInt16(m, &n)
		case oFloat:
			var f float32
			return d.ReadFloat32(m, &f)
		case oInt:
			return d.ReadBigInt(m, &v.big)
		case oDec:
			return d.ReadBigDecimal(m, &v.dec)
		}
		return nil
	})
}

func newOdd() *oddValue {
	n, _ := new(big.Int).SetString("123456789012345678901234567890", 10)
	return &oddValue{big: n, dec: &smithy.BigDecimal{Mantissa: big.NewInt(1234567), Exp: -3}}
}

func BenchmarkSerializeOdd(b *testing.B) {
	for _, c := range cases() {
		if c.rest && c.name != "restJson1" {
			continue
		}
		op := c.op
		if c.rest {
			op = plainOp()
		}
		b.Run(c.name, func(b *testing.B) {
			in := newOdd()
			b.ReportAllocs()
			for b.Loop() {
				if err := c.p.SerializeRequest(context.Background(), op, in, newRequest()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func plainOp() *smithy.OperationSchema {
	return smithy.NewOperationSchema(smithy.NewSchema(id("Put"), smithy.ShapeTypeOperation, 0,
		&traits.HTTP{Method: "POST", URI: "/"}), odd, odd)
}

func BenchmarkDeserializeOdd(b *testing.B) {
	types := &smithy.TypeRegistry{}
	for _, c := range cases() {
		if c.name == "awsQuery" || c.name == "rpcv2Cbor" {
			continue
		}
		op := plainOp()
		b.Run(c.name, func(b *testing.B) {
			r := newRequest()
			if err := c.p.SerializeRequest(context.Background(), op, newOdd(), r); err != nil {
				b.Fatal(err)
			}
			payload, _ := io.ReadAll(r.GetStream())
			b.ReportAllocs()
			for b.Loop() {
				out := &oddValue{}
				if err := c.p.DeserializeResponse(context.Background(), op, types, response(200, http.Header{}, payload), out); err != nil {
					b.Fatal(err)
				}
				if out.texts != 20 || out.big == nil || out.dec == nil {
					b.Fatalf("bad output %+v", out)
				}
			}
		})
	}
}

// ---- documents ----

var (
	docShape = smithy.NewSchema(id("DocShape"), smithy.ShapeTypeStructure, 1)
	docField = docShape.AddMember("Input", prelude.Document)
)

var toolInput = map[string]any{
	"location": "Seattle, WA", "days": 5, "units": "metric",
	"filters": []any{"rain", "wind", "uv"},
	"options": map[string]any{"hourly": true, "precision": 2.5},
}

type docValue struct{ v document.Value }

func (d *docValue) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(docShape)
	s.WriteDocument(docField, d.v)
	s.CloseStruct()
}

func (d *docValue) Deserialize(sd smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(sd, docShape, func(m *smithy.Schema) error {
		return sd.ReadDocument(m, &d.v)
	})
}

func BenchmarkDocumentProtocol(b *testing.B) {
	p := awsjson.New11(service)
	op := smithy.NewOperationSchema(smithy.NewSchema(id("Doc"), smithy.ShapeTypeOperation, 0), docShape, docShape)
	in := &docValue{&document.Opaque{Value: toolInput}}
	b.Run("serialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if err := p.SerializeRequest(context.Background(), op, in, newRequest()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("deserialize", func(b *testing.B) {
		payload := []byte(`{"Input":{"location":"Seattle, WA","days":5,"units":"metric","filters":["rain","wind","uv"],"options":{"hourly":true,"precision":2.5}}}`)
		types := &smithy.TypeRegistry{}
		b.ReportAllocs()
		for b.Loop() {
			out := &docValue{}
			if err := p.DeserializeResponse(context.Background(), op, types, response(200, http.Header{}, payload), out); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// ---- ec2Query ----

func BenchmarkEC2Query(b *testing.B) {
	p := ec2query.New(service)
	op := smithy.NewOperationSchema(smithy.NewSchema(id("Put"), smithy.ShapeTypeOperation, 0), s.body, s.body)
	b.Run("serialize", func(b *testing.B) {
		in := &body{newItems(100)}
		b.ReportAllocs()
		for b.Loop() {
			if err := p.SerializeRequest(context.Background(), op, in, newRequest()); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("deserialize", func(b *testing.B) {
		// ec2Query has no result element inside the response element
		payload := responsePayload(b, benchCase{name: "awsQuery", op: op}, 100)
		payload = bytes.Replace(payload, []byte("<PutResult>"), nil, 1)
		payload = bytes.Replace(payload, []byte("</PutResult>"), nil, 1)
		types := &smithy.TypeRegistry{}
		b.ReportAllocs()
		for b.Loop() {
			out := &body{}
			if err := p.DeserializeResponse(context.Background(), op, types, response(200, http.Header{}, payload), out); err != nil {
				b.Fatal(err)
			}
			if len(out.items) != 100 {
				b.Fatalf("got %d items", len(out.items))
			}
		}
	})
}

// ---- error responses ----

func BenchmarkErrorResponse(b *testing.B) {
	types := &smithy.TypeRegistry{}
	jsonErr := []byte(`{"__type":"com.example#ThrottlingException","message":"Rate exceeded"}`)
	xmlErr := []byte(`<ErrorResponse><Error><Type>Sender</Type><Code>Throttling</Code><Message>Rate exceeded</Message></Error><RequestId>abc</RequestId></ErrorResponse>`)
	ec2Err := []byte(`<Response><Errors><Error><Code>Throttling</Code><Message>Rate exceeded</Message></Error></Errors><RequestID>abc</RequestID></Response>`)
	op := plainOp()
	cborErr := []byte("\xa2\x66__type\x74com.example#Throttling\x67message\x6dRate exceeded")
	for _, c := range []struct {
		name string
		p    protocol
		body []byte
	}{
		{"rpcv2Cbor", rpcv2.NewCBOR(service), cborErr},
		{"awsJson", awsjson.New10(service), jsonErr},
		{"restJson1", restjson1.New(service), jsonErr},
		{"restXml", restxml.New(service), xmlErr},
		{"awsQuery", awsquery.New(service), xmlErr},
		{"ec2Query", ec2query.New(service), ec2Err},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				err := c.p.DeserializeResponse(context.Background(), op, types, response(400, http.Header{"Smithy-Protocol": {"rpc-v2-cbor"}}, c.body), &oddValue{})
				if err == nil {
					b.Fatal("expected an error")
				}
			}
		})
	}
}

// ---- event stream members bound to the payload and headers ----

var (
	audio      = smithy.NewSchema(id("Audio"), smithy.ShapeTypeStructure, 3)
	audioChunk = audio.AddMember("Chunk", prelude.Blob, &traits.EventPayload{})
	audioSeq   = audio.AddMember("Seq", prelude.Integer, &traits.EventHeader{})
	audioAt    = audio.AddMember("At", prelude.Timestamp, &traits.EventHeader{})
	audioUnion = smithy.NewSchema(id("AudioStream"), smithy.ShapeTypeUnion, 1)
	_          = audioUnion.AddMember("audio", audio)
)

type audioEvent struct {
	chunk []byte
	seq   int32
	at    time.Time
}

func (a *audioEvent) Serialize(s smithy.ShapeSerializer) {
	s.WriteStruct(audio)
	s.WriteBlob(audioChunk, a.chunk)
	s.WriteInt32(audioSeq, a.seq)
	s.WriteTime(audioAt, a.at)
	s.CloseStruct()
}

func (a *audioEvent) Deserialize(d smithy.ShapeDeserializer) error {
	return smithy.ReadStruct(d, audio, func(m *smithy.Schema) error {
		switch m {
		case audioChunk:
			return d.ReadBlob(m, &a.chunk)
		case audioSeq:
			return d.ReadInt32(m, &a.seq)
		case audioAt:
			return d.ReadTime(m, &a.at)
		}
		return nil
	})
}

func BenchmarkBoundEvent(b *testing.B) {
	c := &internaleventstream.Codec{
		Serializer:   func() smithy.ShapeSerializer { return internaljson.NewShapeSerializer() },
		Deserializer: func(p []byte) smithy.ShapeDeserializer { return internaljson.NewShapeDeserializer(p) },
		ContentType:  "application/json",
	}
	ev := &audioEvent{chunk: make([]byte, 3200), seq: 7, at: time.Unix(1700000000, 0)}
	variant := audioUnion.Member("audio")
	var w bytes.Buffer
	b.Run("serialize", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			w.Reset()
			if err := c.SerializeEventMessage(audioUnion, variant, ev, &w); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("deserialize", func(b *testing.B) {
		w.Reset()
		if err := c.SerializeEventMessage(audioUnion, variant, ev, &w); err != nil {
			b.Fatal(err)
		}
		types := &smithy.TypeRegistry{Entries: map[string]*smithy.TypeRegistryEntry{
			"bench#Audio": smithy.RegistryEntry[audioEvent](audio),
		}}
		msg := w.Bytes()
		r := bytes.NewReader(msg)
		b.ReportAllocs()
		for b.Loop() {
			r.Reset(msg)
			if _, err := c.DeserializeEventMessage(audioUnion, types, r); err != nil {
				b.Fatal(err)
			}
		}
	})
}
