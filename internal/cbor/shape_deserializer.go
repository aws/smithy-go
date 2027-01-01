package cbor

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"sync"
	"time"

	"github.com/aws/smithy-go"
	"github.com/aws/smithy-go/document"
	"github.com/aws/smithy-go/internal/serde"
)

// ShapeDeserializer implements unmarshaling of CBOR into Smithy shapes.
type ShapeDeserializer struct {
	sc   Scanner
	head serde.Stack[deserCtx]
	opts ShapeDeserializerOptions

	arena serde.StringArena
}

type deserCtxKind byte

const (
	deserCtxList deserCtxKind = iota
	deserCtxMap
	deserCtxStruct
	deserCtxUnion
)

type deserCtx struct {
	kind      deserCtxKind
	schema    *smithy.Schema
	remaining int
}

// ShapeDeserializerOptions configures ShapeDeserializer.
type ShapeDeserializerOptions struct{}

var _ smithy.ShapeDeserializer = (*ShapeDeserializer)(nil)

var deserPool = sync.Pool{
	New: func() any {
		return &ShapeDeserializer{head: serde.NewStack[deserCtx]()}
	},
}

// NewShapeDeserializer creates a new ShapeDeserializer.
func NewShapeDeserializer(p []byte, opts ...func(*ShapeDeserializerOptions)) *ShapeDeserializer {
	d := deserPool.Get().(*ShapeDeserializer)
	d.sc = Scanner{p: p}
	d.head.Reset()
	d.opts = ShapeDeserializerOptions{}
	for _, fn := range opts {
		fn(&d.opts)
	}
	d.arena.Reset(len(p) / serde.ArenaPayloadFactor)
	return d
}

// Close returns the deserializer to the pool for reuse. The deserializer must
// not be used afterwards. Values it has read remain valid.
func (d *ShapeDeserializer) Close() {
	// drop references to the payload and the arena so the pool does not pin them
	d.sc = Scanner{}
	d.head.Reset()
	d.arena.Reset(0)
	deserPool.Put(d)
}

// ReadNil implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadNil(s *smithy.Schema) (bool, error) {
	return d.sc.readNil()
}

// ReadInt8 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadInt8(s *smithy.Schema, v *int8) error {
	return readInt(d, v, math.MinInt8, math.MaxInt8)
}

// ReadInt16 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadInt16(s *smithy.Schema, v *int16) error {
	return readInt(d, v, math.MinInt16, math.MaxInt16)
}

// ReadInt32 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadInt32(s *smithy.Schema, v *int32) error {
	return readInt(d, v, math.MinInt32, math.MaxInt32)
}

// ReadInt64 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadInt64(s *smithy.Schema, v *int64) error {
	return readInt(d, v, math.MinInt64, math.MaxInt64)
}

// ReadFloat32 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadFloat32(s *smithy.Schema, v *float32) error {
	return readFloat(d, v)
}

// ReadFloat64 implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadFloat64(s *smithy.Schema, v *float64) error {
	return readFloat(d, v)
}

// ReadBool implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadBool(s *smithy.Schema, v *bool) error {
	if d.sc.eof() {
		return errUnexpectedEOF
	}
	if d.sc.peekMajor() != majorType7 {
		return fmt.Errorf("expected bool, got major type %d", d.sc.peekMajor())
	}
	minor := d.sc.peekMinor()
	switch minor {
	case major7True:
		*v = true
		d.sc.off++
		return nil
	case major7False:
		*v = false
		d.sc.off++
		return nil
	default:
		return fmt.Errorf("expected bool, got minor %d", minor)
	}
}

// ReadString implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadString(s *smithy.Schema, v *string) error {
	b, err := d.sc.readStringBytes()
	if err != nil {
		return err
	}

	d.arena.Ensure(len(b), len(d.sc.p)-d.sc.off)
	*v = d.arena.String(b)
	return nil
}

// ReadTime implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadTime(schema *smithy.Schema, v *time.Time) error {
	if d.sc.eof() {
		return errUnexpectedEOF
	}

	if d.sc.peekMajor() != majorTypeTag {
		return fmt.Errorf("expected tag for timestamp, got major type %d", d.sc.peekMajor())
	}
	tagID, err := d.sc.readArg()
	if err != nil {
		return err
	}
	if tagID != 1 {
		return fmt.Errorf("expected tag 1 for timestamp, got %d", tagID)
	}

	if d.sc.eof() {
		return errUnexpectedEOF
	}

	major := d.sc.peekMajor()
	switch major {
	case majorTypeUint, majorTypeNegInt:
		secs, err := d.sc.readInt64()
		if err != nil {
			return err
		}
		*v = time.Unix(secs, 0)
		return nil
	case majorType7:
		f, err := d.sc.readFloat64()
		if err != nil {
			return err
		}
		*v = time.UnixMilli(int64(f * 1e3))
		return nil
	default:
		return fmt.Errorf("unexpected major type %d in timestamp tag", major)
	}
}

// ReadBlob implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadBlob(s *smithy.Schema, v *[]byte) error {
	if isNil, err := d.ReadNil(s); isNil || err != nil {
		return err
	}

	if d.sc.peekMajor() != majorTypeSlice {
		return fmt.Errorf("expected byte string, got major type %d", d.sc.peekMajor())
	}

	if d.sc.peekMinor() == minorIndefinite {
		d.sc.off++
		b := []byte{}
		for {
			if d.sc.eof() {
				return errUnexpectedEOF
			}
			if d.sc.atBreak() {
				d.sc.off++
				*v = b
				return nil
			}
			if d.sc.peekMajor() != majorTypeSlice {
				return fmt.Errorf("expected byte string chunk, got major type %d", d.sc.peekMajor())
			}
			clen, err := d.sc.readArg()
			if err != nil {
				return err
			}
			chunk, err := d.sc.take(clen)
			if err != nil {
				return err
			}
			b = append(b, chunk...)
		}
	}

	slen, err := d.sc.readArg()
	if err != nil {
		return err
	}
	b, err := d.sc.take(slen)
	if err != nil {
		return err
	}
	*v = make([]byte, len(b))
	copy(*v, b)
	return nil
}

// ReadList implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadList(s *smithy.Schema) error {
	if d.sc.eof() {
		return errUnexpectedEOF
	}

	if d.sc.peekMajor() != majorTypeList {
		return fmt.Errorf("expected list, got major type %d", d.sc.peekMajor())
	}
	if d.sc.peekMinor() == minorIndefinite {
		d.sc.off++
		d.head.Push(deserCtx{kind: deserCtxList, remaining: -1})
		return nil
	}
	count, err := d.sc.readCount()
	if err != nil {
		return err
	}
	d.head.Push(deserCtx{kind: deserCtxList, remaining: count})
	return nil
}

// ReadListItem implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadListItem(s *smithy.Schema) (bool, error) {
	lc := d.head.Top()
	if lc == nil || lc.kind != deserCtxList {
		return false, fmt.Errorf("ReadListItem called without ReadList")
	}

	if lc.remaining == -1 {
		if d.sc.atBreak() {
			d.sc.off++
			d.head.Pop()
			return false, nil
		}
		return true, nil
	}
	if lc.remaining <= 0 {
		d.head.Pop()
		return false, nil
	}
	lc.remaining--
	return true, nil
}

// ReadMap implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadMap(s *smithy.Schema) error {
	if d.sc.eof() {
		return errUnexpectedEOF
	}

	if d.sc.peekMajor() != majorTypeMap {
		return fmt.Errorf("expected map, got major type %d", d.sc.peekMajor())
	}
	if d.sc.peekMinor() == minorIndefinite {
		d.sc.off++
		d.head.Push(deserCtx{kind: deserCtxMap, remaining: -1})
		return nil
	}
	count, err := d.sc.readCount()
	if err != nil {
		return err
	}
	d.head.Push(deserCtx{kind: deserCtxMap, remaining: count})
	return nil
}

// ReadMapKey implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadMapKey(s *smithy.Schema) (string, bool, error) {
	mc := d.head.Top()
	if mc == nil || mc.kind != deserCtxMap {
		return "", false, errors.New("ReadMapKey called without ReadMap")
	}

	if mc.remaining == -1 {
		if d.sc.atBreak() {
			d.sc.off++
			d.head.Pop()
			return "", false, nil
		}
	} else {
		if mc.remaining <= 0 {
			d.head.Pop()
			return "", false, nil
		}
		mc.remaining--
	}

	var key string
	if err := d.ReadString(nil, &key); err != nil {
		return "", false, err
	}
	return key, true, nil
}

// ReadStruct implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadStruct(s *smithy.Schema) error {
	if isNil, err := d.ReadNil(s); isNil || err != nil {
		return err
	}

	if d.sc.peekMajor() != majorTypeMap {
		return fmt.Errorf("expected map for struct, got major type %d", d.sc.peekMajor())
	}
	if d.sc.peekMinor() == minorIndefinite {
		d.sc.off++
		d.head.Push(deserCtx{kind: deserCtxStruct, schema: s, remaining: -1})
		return nil
	}
	count, err := d.sc.readCount()
	if err != nil {
		return err
	}
	d.head.Push(deserCtx{kind: deserCtxStruct, schema: s, remaining: count})
	return nil
}

// ReadStructMember implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadStructMember() (*smithy.Schema, error) {
	sc := d.head.Top()
	if sc == nil || sc.kind != deserCtxStruct {
		return nil, fmt.Errorf("ReadStructMember called without ReadStruct")
	}

	if sc.remaining == -1 {
		if d.sc.atBreak() {
			d.sc.off++
			d.head.Pop()
			return nil, nil
		}
	} else {
		if sc.remaining <= 0 {
			d.head.Pop()
			return nil, nil
		}
		sc.remaining--
	}

	key, err := d.sc.readStringBytes()
	if err != nil {
		return nil, err
	}

	member := sc.schema.Member(serde.UnsafeString(key))
	if member == nil {
		if err := d.sc.skip(); err != nil {
			return nil, err
		}
		return d.ReadStructMember()
	}

	if isNil, err := d.ReadNil(member); err != nil {
		return nil, err
	} else if isNil {
		return d.ReadStructMember()
	}

	return member, nil
}

// ReadUnion implements [smithy.ShapeDeserializer].
func (d *ShapeDeserializer) ReadUnion(s *smithy.Schema) (*smithy.Schema, error) {
	top := d.head.Top()
	if top == nil || top.kind != deserCtxUnion || top.schema != s { // first call: open the map
		if d.sc.eof() {
			return nil, errUnexpectedEOF
		}
		if d.sc.peekMajor() != majorTypeMap {
			return nil, fmt.Errorf("expected map for union, got major type %d", d.sc.peekMajor())
		}
		if d.sc.peekMinor() == minorIndefinite {
			d.sc.off++
			d.head.Push(deserCtx{kind: deserCtxUnion, schema: s, remaining: -1})
		} else {
			count, err := d.sc.readCount()
			if err != nil {
				return nil, err
			}
			d.head.Push(deserCtx{kind: deserCtxUnion, schema: s, remaining: count})
		}
	}

	uc := d.head.Top()
	for {
		if uc.remaining == -1 {
			if d.sc.atBreak() {
				d.sc.off++
				d.head.Pop()
				return nil, nil
			}
		} else if uc.remaining <= 0 {
			d.head.Pop()
			return nil, nil
		} else {
			uc.remaining--
		}

		key, err := d.sc.readStringBytes()
		if err != nil {
			return nil, err
		}

		if !d.sc.eof() && d.sc.peekMajor() == majorType7 {
			minor := d.sc.peekMinor()
			if minor == major7Nil || minor == major7Undefined {
				d.sc.off++
				continue
			}
		}

		member := s.Member(serde.UnsafeString(key))
		if member == nil {
			if err := d.sc.skip(); err != nil {
				return nil, err
			}
			continue
		}

		return member, nil
	}
}

// ReadDocument is unimplemented and will panic.
func (d *ShapeDeserializer) ReadDocument(schema *smithy.Schema, v *document.Value) error {
	panic("unimplemented")
}

type tint interface {
	int8 | int16 | int32 | int64
}

func readInt[T tint](d *ShapeDeserializer, v *T, min, max int64) error {
	n, err := d.sc.readInt64()
	if err != nil {
		return err
	}
	if n < min || n > max {
		return fmt.Errorf("int %d exceeds %T range", n, *v)
	}
	*v = T(n)
	return nil
}

type tfloat interface {
	float32 | float64
}

func readFloat[T tfloat](d *ShapeDeserializer, v *T) error {
	n, err := d.sc.readFloat64()
	if err != nil {
		return err
	}
	*v = T(n)
	return nil
}

// GetProtocolErrorInfo decodes error type/message from a CBOR response body.
func GetProtocolErrorInfo(p []byte) (typ, message string, err error) {
	sc := Scanner{p: p}
	if sc.eof() {
		return "", "", errUnexpectedEOF
	}

	if sc.peekMajor() != majorTypeMap {
		return "", "", sc.skip()
	}

	n, indefinite, err := sc.readLen()
	if err != nil {
		return "", "", err
	}

	for i := 0; indefinite || i < n; i++ {
		if indefinite && sc.atBreak() {
			break
		}

		key, err := sc.readStringBytes()
		if err != nil {
			return "", "", err
		}

		switch string(key) {
		case "__type":
			typ, err = sc.readStringOrSkip(1)
		case "message":
			message, err = sc.readStringOrSkip(1)
		default:
			err = sc.skipDepth(1)
		}
		if err != nil {
			return "", "", err
		}
	}

	if indefinite {
		if err := sc.readBreak(); err != nil {
			return "", "", err
		}
	}
	return typ, message, nil
}

// ReadBigInt implements [smithy.ShapeDeserializer].
//
// A bigInteger arrives as an RFC 8949 bignum (tag 2 or tag 3). A plain CBOR
// integer is also accepted, since every such value is a valid bigInteger and a
// peer is free to encode small values compactly.
func (d *ShapeDeserializer) ReadBigInt(s *smithy.Schema, v **big.Int) error {
	if isNil, err := d.ReadNil(s); isNil || err != nil {
		return err
	}
	n, err := d.sc.readBigInt()
	if err != nil {
		return err
	}
	*v = n
	return nil
}

// ReadBigDecimal implements [smithy.ShapeDeserializer].
//
// A bigDecimal arrives as an RFC 8949 tag 4 decimal fraction. A bignum or plain
// integer is also accepted, since those denote decimals with a zero exponent.
//
// [smithy.BigDecimal] already holds a mantissa and exponent, so this is a
// direct decode with no text conversion.
func (d *ShapeDeserializer) ReadBigDecimal(s *smithy.Schema, v **smithy.BigDecimal) error {
	if isNil, err := d.ReadNil(s); isNil || err != nil {
		return err
	}
	if d.sc.eof() {
		return errUnexpectedEOF
	}

	// Anything that isn't a tag 4 is an integral value; read it as one.
	if !d.sc.atDecimalFraction() {
		n, err := d.sc.readBigInt()
		if err != nil {
			return err
		}
		*v = &smithy.BigDecimal{Mantissa: n, Exp: 0}
		return nil
	}

	if _, err := d.sc.readArg(); err != nil { // consume tag 4
		return err
	}

	if d.sc.eof() {
		return errUnexpectedEOF
	}
	if d.sc.peekMajor() != majorTypeList {
		return fmt.Errorf("expected array in decimal fraction, got major type %d", d.sc.peekMajor())
	}
	indefinite := d.sc.peekMinor() == minorIndefinite
	if indefinite {
		d.sc.off++
	} else {
		n, err := d.sc.readArg()
		if err != nil {
			return err
		}
		if n != 2 {
			return fmt.Errorf("decimal fraction must have 2 elements, got %d", n)
		}
	}

	exponent, err := d.sc.readInt64()
	if err != nil {
		return fmt.Errorf("decimal fraction exponent: %w", err)
	}

	mantissa, err := d.sc.readBigInt()
	if err != nil {
		return fmt.Errorf("decimal fraction mantissa: %w", err)
	}

	if indefinite {
		if d.sc.eof() {
			return errUnexpectedEOF
		}
		if !d.sc.atBreak() {
			return fmt.Errorf("decimal fraction must have 2 elements")
		}
		d.sc.off++
	}

	*v = &smithy.BigDecimal{Mantissa: mantissa, Exp: exponent}
	return nil
}
