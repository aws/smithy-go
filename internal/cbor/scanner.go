package cbor

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
)

var (
	errUnexpectedEOF  = errors.New("unexpected end of CBOR data")
	errMaxDepth       = errors.New("max nesting depth exceeded")
	errLengthOverflow = errors.New("length exceeds max int")
)

// breakCode is the stop code that ends an indefinite-length item.
const breakCode = 0xff

// maxLosslessFloat64 is the largest magnitude below which every integer is
// exactly representable as a float64.
const maxLosslessFloat64 = 1 << 53

// maxSkipDepth bounds the nesting that skip will follow. It matches the limit
// in encoding/cbor and the smithy-rs default.
const maxSkipDepth = 128

// Scanner reads CBOR data items sequentially from a byte slice.
//
// It owns the position in the payload and knows the wire format only. It has
// no knowledge of schemas. [ShapeDeserializer] layers schema-driven reads on
// top of it, and schema-less consumers use [Scanner.Next].
type Scanner struct {
	p   []byte
	off int
}

// NewScanner returns a Scanner positioned at the start of p.
func NewScanner(p []byte) *Scanner {
	return &Scanner{p: p}
}

// atBreak reports whether the next byte is the break stop code.
func (s *Scanner) atBreak() bool {
	return s.off < len(s.p) && s.p[s.off] == breakCode
}

// readNil consumes a null or undefined item if one is next.
func (s *Scanner) readNil() (bool, error) {
	if s.eof() {
		return false, errUnexpectedEOF
	}

	if s.peekMajor() == majorType7 {
		minor := s.peekMinor()
		if minor == major7Nil || minor == major7Undefined {
			s.off++
			return true, nil
		}
	}
	return false, nil
}

// readLen consumes the head of an array or map and returns its length and
// whether it is indefinite. The caller must have checked the major type.
func (s *Scanner) readLen() (n int, indefinite bool, err error) {
	if s.peekMinor() == minorIndefinite {
		s.off++
		return 0, true, nil
	}

	n, err = s.readCount()
	return n, false, err
}

// readCount reads the length argument of an array or map head. A count that
// does not fit in an int is an error: converting it would yield a negative
// length that reads as an empty or indefinite container.
func (s *Scanner) readCount() (int, error) {
	count, err := s.readArg()
	if err != nil {
		return 0, err
	}
	if count > math.MaxInt {
		return 0, fmt.Errorf("%w: %d", errLengthOverflow, count)
	}

	return int(count), nil
}

func (s *Scanner) eof() bool {
	return s.off >= len(s.p)
}

func (s *Scanner) take(n uint64) ([]byte, error) {
	remaining := len(s.p) - s.off
	if remaining < 0 || n > uint64(remaining) {
		return nil, fmt.Errorf("length %d exceeds remaining data", n)
	}

	end := s.off + int(n)
	b := s.p[s.off:end]
	s.off = end
	return b, nil
}

func (s *Scanner) peekMajor() majorType {
	return majorType(s.p[s.off] & 0xe0 >> 5)
}

func (s *Scanner) peekMinor() byte {
	return s.p[s.off] & 0x1f
}

func (s *Scanner) readArg() (uint64, error) {
	if s.eof() {
		return 0, errUnexpectedEOF
	}

	minor := s.peekMinor()
	if minor < minorArg1 {
		s.off++
		return uint64(minor), nil
	}

	idx := int(minor - minorArg1)
	if idx < 0 || idx >= len(argSizes) {
		return 0, fmt.Errorf("unexpected minor value %d", minor)
	}

	n := argSizes[idx]
	if s.off+1+n > len(s.p) {
		return 0, errUnexpectedEOF
	}

	buf := s.p[s.off+1 : s.off+1+n]
	s.off += 1 + n

	switch n {
	case 1:
		return uint64(buf[0]), nil
	case 2:
		return uint64(binary.BigEndian.Uint16(buf)), nil
	case 4:
		return uint64(binary.BigEndian.Uint32(buf)), nil
	default:
		return binary.BigEndian.Uint64(buf), nil
	}
}

func (s *Scanner) readInt64() (int64, error) {
	if s.eof() {
		return 0, errUnexpectedEOF
	}

	major := s.peekMajor()
	switch major {
	case majorTypeUint:
		v, err := s.readArg()
		if err != nil {
			return 0, err
		}
		if v > math.MaxInt64 {
			return 0, fmt.Errorf("cbor uint %d exceeds max int64", v)
		}
		return int64(v), nil
	case majorTypeNegInt:
		v, err := s.readArg()
		if err != nil {
			return 0, err
		}
		// CBOR negint: actual value is -1 - v
		if v > math.MaxInt64 {
			return 0, fmt.Errorf("cbor negint exceeds min int64")
		}
		return -1 - int64(v), nil
	default:
		return 0, fmt.Errorf("expected integer, got major type %d", major)
	}
}

func (s *Scanner) readFloat64() (float64, error) {
	if s.eof() {
		return 0, errUnexpectedEOF
	}

	major := s.peekMajor()
	switch major {
	case majorType7:
		minor := s.peekMinor()
		switch minor {
		case major7Float16:
			if s.off+3 > len(s.p) {
				return 0, errUnexpectedEOF
			}
			bits := binary.BigEndian.Uint16(s.p[s.off+1 : s.off+3])
			s.off += 3
			return float64(math.Float32frombits(float16to32(bits))), nil
		case major7Float32:
			if s.off+5 > len(s.p) {
				return 0, errUnexpectedEOF
			}
			bits := binary.BigEndian.Uint32(s.p[s.off+1 : s.off+5])
			s.off += 5
			return float64(math.Float32frombits(bits)), nil
		case major7Float64:
			if s.off+9 > len(s.p) {
				return 0, errUnexpectedEOF
			}
			bits := binary.BigEndian.Uint64(s.p[s.off+1 : s.off+9])
			s.off += 9
			return math.Float64frombits(bits), nil
		default:
			return 0, fmt.Errorf("given majorType7, expected a minor of float type, instead got %d", minor)
		}
	case majorTypeUint:
		v, err := s.readArg()
		if err != nil {
			return 0, err
		}
		if v > maxLosslessFloat64 {
			return 0, fmt.Errorf("cbor uint %d exceeds max lossless float64 value", v)
		}
		return float64(v), nil
	case majorTypeNegInt:
		v, err := s.readArg()
		if err != nil {
			return 0, err
		}
		if v >= maxLosslessFloat64 {
			return 0, fmt.Errorf("cbor negint -1-%d exceeds min lossless float64 value", v)
		}
		return -1 - float64(v), nil
	default:
		return 0, fmt.Errorf("expected float, got major type %d", major)
	}
}

// readStringBytes reads a string token and returns its contents without
// materializing a string. For the definite-length form the result aliases the
// payload, so callers that retain it must copy.
func (s *Scanner) readStringBytes() ([]byte, error) {
	if s.eof() {
		return nil, errUnexpectedEOF
	}

	if s.peekMajor() != majorTypeString {
		return nil, fmt.Errorf("expected string, got major type %d", s.peekMajor())
	}

	if s.peekMinor() == minorIndefinite {
		s.off++
		var result []byte
		for s.off < len(s.p) && s.p[s.off] != breakCode {
			if s.peekMajor() != majorTypeString {
				return nil, fmt.Errorf("expected string chunk, got major type %d", s.peekMajor())
			}
			slen, err := s.readArg()
			if err != nil {
				return nil, err
			}
			chunk, err := s.take(slen)
			if err != nil {
				return nil, err
			}
			result = append(result, chunk...)
		}
		if err := s.readBreak(); err != nil {
			return nil, err
		}
		return result, nil
	}

	slen, err := s.readArg()
	if err != nil {
		return nil, err
	}

	return s.take(slen)
}

func (s *Scanner) readBigInt() (*big.Int, error) {
	if s.eof() {
		return nil, errUnexpectedEOF
	}

	major := s.peekMajor()
	if major == majorTypeUint || major == majorTypeNegInt {
		arg, err := s.readArg()
		if err != nil {
			return nil, err
		}

		n := new(big.Int).SetUint64(arg)
		if major == majorTypeNegInt {
			n.Neg(n)
			n.Sub(n, bigOne)
		}
		return n, nil
	}

	if major != majorTypeTag {
		return nil, fmt.Errorf("expected bignum or integer, got major type %d", major)
	}

	tag, err := s.readArg()
	if err != nil {
		return nil, err
	}
	if tag != tagUnsignedBignum && tag != tagNegBignum {
		return nil, fmt.Errorf("expected bignum tag 2 or 3, got tag %d", tag)
	}

	b, err := s.readByteString()
	if err != nil {
		return nil, fmt.Errorf("bignum magnitude: %w", err)
	}
	n := new(big.Int).SetBytes(b)

	if tag == tagNegBignum {
		// tag 3 encodes -1 - n
		n.Neg(n)
		n.Sub(n, bigOne)
	}
	return n, nil
}

// readByteString reads a byte string of definite or indefinite length. For a
// definite length the result aliases the payload.
func (s *Scanner) readByteString() ([]byte, error) {
	if s.eof() {
		return nil, errUnexpectedEOF
	}
	if s.peekMajor() != majorTypeSlice {
		return nil, fmt.Errorf("expected byte string, got major type %d", s.peekMajor())
	}

	if s.peekMinor() != minorIndefinite {
		n, err := s.readArg()
		if err != nil {
			return nil, err
		}
		return s.take(n)
	}

	s.off++
	b := []byte{}
	for {
		if s.eof() {
			return nil, errUnexpectedEOF
		}
		if s.p[s.off] == breakCode {
			s.off++
			return b, nil
		}
		if s.peekMajor() != majorTypeSlice || s.peekMinor() == minorIndefinite {
			return nil, fmt.Errorf("expected definite length byte string chunk")
		}

		chunk, err := s.readByteString()
		if err != nil {
			return nil, err
		}
		b = append(b, chunk...)
	}
}

// skip consumes the next data item, including everything nested in it,
// without interpreting it.
func (s *Scanner) skip() error {
	return s.skipDepth(0)
}

func (s *Scanner) skipDepth(depth int) error {
	if s.eof() {
		return errUnexpectedEOF
	}
	major := s.peekMajor()
	switch major {
	case majorTypeUint, majorTypeNegInt:
		_, err := s.readArg()
		return err
	case majorTypeSlice, majorTypeString:
		if s.peekMinor() == minorIndefinite {
			return s.skipIndefiniteBytes(major)
		}
		slen, err := s.readArg()
		if err != nil {
			return err
		}
		_, err = s.take(slen)
		return err
	case majorTypeList, majorTypeMap:
		if depth >= maxSkipDepth {
			return errMaxDepth
		}

		if s.peekMinor() == minorIndefinite {
			s.off++
			for !s.eof() && s.p[s.off] != breakCode {
				if err := s.skipEntry(major, depth+1); err != nil {
					return err
				}
			}
			return s.readBreak()
		}
		count, err := s.readCount()
		if err != nil {
			return err
		}
		for range count {
			if err := s.skipEntry(major, depth+1); err != nil {
				return err
			}
		}
		return nil
	case majorTypeTag:
		if depth >= maxSkipDepth {
			return errMaxDepth
		}

		_, err := s.readArg()
		if err != nil {
			return err
		}
		return s.skipDepth(depth + 1) // skip the tagged value
	case majorType7:
		minor := s.peekMinor()
		switch minor {
		case major7False, major7True, major7Nil, major7Undefined:
			s.off++
			return nil
		case major7Float16, major7Float32, major7Float64:
			n := 1 + major7ExtraSizes[minor-minorArg1]
			if s.off+n > len(s.p) {
				return errUnexpectedEOF
			}
			s.off += n
			return nil
		default:
			return fmt.Errorf("unexpected minor value %d", minor)
		}
	default:
		return fmt.Errorf("unexpected major type %d", major)
	}
}

// skipEntry consumes one array element or map entry.
func (s *Scanner) skipEntry(major majorType, depth int) error {
	if major == majorTypeMap {
		if s.eof() {
			return errUnexpectedEOF
		}
		if s.peekMajor() != majorTypeString {
			return fmt.Errorf("unexpected major type %d for map key", s.peekMajor())
		}
		if err := s.skipDepth(depth); err != nil {
			return err
		}
	}
	return s.skipDepth(depth)
}

// skipIndefiniteBytes consumes an indefinite-length byte or text string, whose
// chunks must be definite-length items of the same major type.
func (s *Scanner) skipIndefiniteBytes(major majorType) error {
	s.off++ // skip the indefinite marker
	for !s.eof() && s.p[s.off] != breakCode {
		if s.peekMajor() != major {
			return fmt.Errorf("unexpected major type %d in indefinite string", s.peekMajor())
		}
		if s.peekMinor() == minorIndefinite {
			return errors.New("nested indefinite string")
		}

		n, err := s.readArg()
		if err != nil {
			return err
		}
		if _, err := s.take(n); err != nil {
			return err
		}
	}
	return s.readBreak()
}

// readStringOrSkip reads the next item as a string, or consumes it and returns
// "" if it is anything else.
func (s *Scanner) readStringOrSkip(depth int) (string, error) {
	if s.eof() {
		return "", errUnexpectedEOF
	}

	if s.peekMajor() != majorTypeString {
		return "", s.skipDepth(depth)
	}

	b, err := s.readStringBytes()
	return string(b), err
}

// readBreak consumes a break stop code.
func (s *Scanner) readBreak() error {
	if s.eof() {
		return errUnexpectedEOF
	}
	if s.p[s.off] != breakCode {
		return fmt.Errorf("expected break, got %#x", s.p[s.off])
	}

	s.off++
	return nil
}

// atDecimalFraction reports whether the next value is a tag 4, without
// consuming anything. Tag 4 may be encoded in the initial byte or, less
// compactly, with a one-byte argument.
func (s *Scanner) atDecimalFraction() bool {
	if s.eof() || s.peekMajor() != majorTypeTag {
		return false
	}

	off := s.off
	tag, err := s.readArg()
	s.off = off
	return err == nil && tag == tagDecimalFraction
}
