package cbor

import (
	"fmt"
)

// Kind identifies the type of data item that [Scanner.Next] returned.
type Kind uint8

const (
	// KindUint is an unsigned integer. Token.Uint holds the value.
	KindUint Kind = iota + 1

	// KindNegInt is a negative integer. Token.Uint holds the encoded argument
	// n, and the value is -1-n.
	KindNegInt

	// KindBytes is a byte string. Token.Bytes holds the contents.
	KindBytes

	// KindString is a text string. Token.Bytes holds the contents.
	KindString

	// KindArray is the head of an array. Token.Len holds the element count
	// unless Token.Indefinite is set, in which case the array is closed by a
	// [KindBreak].
	KindArray

	// KindMap is the head of a map. Token.Len holds the entry count unless
	// Token.Indefinite is set, in which case the map is closed by a
	// [KindBreak]. Keys and values follow in alternation.
	KindMap

	// KindTag is the head of a tagged item. Token.Uint holds the tag number,
	// and the tagged item follows.
	KindTag

	// KindBool is a boolean. Token.Bool holds the value.
	KindBool

	// KindNull is null.
	KindNull

	// KindUndefined is undefined.
	KindUndefined

	// KindFloat is a half, single or double precision float. Token.Float holds
	// the value.
	KindFloat

	// KindBreak is the stop code that ends an indefinite array or map.
	KindBreak
)

// Token is a single data item head read by [Scanner.Next]. The contents of
// Bytes alias the scanned payload for definite-length items.
type Token struct {
	Kind       Kind
	Bool       bool
	Indefinite bool
	Len        int
	Uint       uint64
	Float      float64
	Bytes      []byte
}

// Next reads the next data item head. Containers and tags are not descended
// into: the caller reads their contents with further calls.
//
// Next does not track nesting, so it is up to the caller to match a
// [KindBreak] with the indefinite array or map that it ends.
func (s *Scanner) Next() (Token, error) {
	if s.eof() {
		return Token{}, errUnexpectedEOF
	}

	switch s.peekMajor() {
	case majorTypeUint:
		v, err := s.readArg()
		return Token{Kind: KindUint, Uint: v}, err
	case majorTypeNegInt:
		v, err := s.readArg()
		return Token{Kind: KindNegInt, Uint: v}, err
	case majorTypeSlice:
		b, err := s.readByteString()
		return Token{Kind: KindBytes, Bytes: b}, err
	case majorTypeString:
		b, err := s.readStringBytes()
		return Token{Kind: KindString, Bytes: b}, err
	case majorTypeList:
		n, indef, err := s.readLen()
		return Token{Kind: KindArray, Len: n, Indefinite: indef}, err
	case majorTypeMap:
		n, indef, err := s.readLen()
		return Token{Kind: KindMap, Len: n, Indefinite: indef}, err
	case majorTypeTag:
		v, err := s.readArg()
		return Token{Kind: KindTag, Uint: v}, err
	default:
		return s.nextSimple()
	}
}

func (s *Scanner) nextSimple() (Token, error) {
	switch minor := s.peekMinor(); minor {
	case major7False, major7True:
		s.off++
		return Token{Kind: KindBool, Bool: minor == major7True}, nil
	case major7Nil:
		s.off++
		return Token{Kind: KindNull}, nil
	case major7Undefined:
		s.off++
		return Token{Kind: KindUndefined}, nil
	case major7Float16, major7Float32, major7Float64:
		f, err := s.readFloat64()
		return Token{Kind: KindFloat, Float: f}, err
	case minorIndefinite:
		s.off++
		return Token{Kind: KindBreak}, nil
	default:
		return Token{}, fmt.Errorf("unexpected minor value %d", minor)
	}
}
