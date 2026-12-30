package eventstream

import (
	"bytes"
	"io"
	"sort"
	"strings"
	"testing"
	"testing/iotest"
)

func TestDecoder_Decode_Truncated(t *testing.T) {
	const (
		preludeLen = 12
		// a string header named with one byte: name length, name, type,
		// value length and the value
		headerOverhead = 1 + 1 + 1 + 2
		valueLen       = 20000
		headerLen      = headerOverhead + valueLen
	)
	largeValue := StringValue(strings.Repeat("v", valueLen))
	largePayload := bytes.Repeat([]byte("p"), maxPresizedPayload+maxPresizedPayload/2)

	largeHeaders := func() Headers {
		var hs Headers
		hs.Set("a", largeValue)
		hs.Set("b", largeValue)
		return hs
	}

	cases := map[string]struct {
		message    Message
		headersLen int
	}{
		"small": {
			message: Message{
				Headers: Headers{{Name: "a", Value: StringValue("value")}},
				Payload: []byte("payload"),
			},
			headersLen: headerOverhead + len("value"),
		},
		"large headers": {
			message:    Message{Headers: largeHeaders(), Payload: []byte("payload")},
			headersLen: 2 * headerLen,
		},
		"large payload": {
			message:    Message{Payload: largePayload},
			headersLen: 0,
		},
		"large headers and payload": {
			message:    Message{Headers: largeHeaders(), Payload: largePayload},
			headersLen: 2 * headerLen,
		},
	}

	ends := map[string]func([]byte) io.Reader{
		"clean end": func(b []byte) io.Reader {
			return bytes.NewReader(b)
		},
		"eof with data": func(b []byte) io.Reader {
			return iotest.DataErrReader(bytes.NewReader(b))
		},
		"short reads": func(b []byte) io.Reader {
			return iotest.HalfReader(bytes.NewReader(b))
		},
		"broken connection": func(b []byte) io.Reader {
			return io.MultiReader(bytes.NewReader(b), iotest.ErrReader(io.ErrUnexpectedEOF))
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.headersLen > 0 && name != "small" && c.headersLen <= maxPresizedHeaders {
				t.Fatalf("header block of %d bytes does not exceed %d", c.headersLen, maxPresizedHeaders)
			}

			var encoded bytes.Buffer
			if err := NewEncoder().Encode(&encoded, c.message); err != nil {
				t.Fatal(err)
			}
			full := encoded.Bytes()

			headersEnd := preludeLen + c.headersLen
			boundaries := []int{
				4,          // after the total length
				preludeLen, // after the prelude
				headersEnd, // after the headers
				len(full) - 4,
			}
			if c.headersLen > headerLen {
				first := preludeLen
				second := preludeLen + headerLen
				boundaries = append(boundaries,
					first+1, first+2, first+3, first+5, first+5+valueLen/2, // inside the first header
					second,                                            // between headers
					second+1, second+3, second+5, second+5+valueLen/2, // inside the second header
				)
			}
			if payloadLen := len(c.message.Payload); payloadLen > 0 {
				boundaries = append(boundaries, headersEnd+payloadLen/2, headersEnd+payloadLen-1)
			}

			for endName, end := range ends {
				t.Run(endName, func(t *testing.T) {
					for _, n := range cutOffsets(len(full), boundaries) {
						_, err := NewDecoder().Decode(end(full[:n]), nil)
						if err != io.ErrUnexpectedEOF {
							t.Errorf("cut after %d of %d bytes: expect %v, got %v", n, len(full), io.ErrUnexpectedEOF, err)
						}
					}
				})
			}

			if _, err := NewDecoder().Decode(bytes.NewReader(full), nil); err != nil {
				t.Errorf("full message: expect no error, got %v", err)
			}
		})
	}
}

// cutOffsets returns every offset for a short message. For a long one it
// returns the bytes around each boundary, the first and last bytes and a
// stride through the rest.
func cutOffsets(length int, boundaries []int) []int {
	if length <= 256 {
		offsets := make([]int, 0, length-1)
		for n := 1; n < length; n++ {
			offsets = append(offsets, n)
		}
		return offsets
	}

	seen := map[int]bool{}
	add := func(n int) {
		if n > 0 && n < length {
			seen[n] = true
		}
	}
	for n := 1; n <= 16; n++ {
		add(n)
		add(length - n)
	}
	for _, b := range boundaries {
		add(b - 1)
		add(b)
		add(b + 1)
	}
	for n := 1; n < length; n += length/16 + 1 {
		add(n)
	}

	offsets := make([]int, 0, len(seen))
	for n := range seen {
		offsets = append(offsets, n)
	}
	sort.Ints(offsets)
	return offsets
}
