package http

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type nonSeekable struct{ io.Reader }

type badSeeker struct{ io.Reader }

func (badSeeker) Seek(int64, int) (int64, error) { return 0, errors.New("seek failed") }

func TestSetStreamNoCloneMatchesSetStream(t *testing.T) {
	cases := map[string]func() io.Reader{
		"bytes":        func() io.Reader { return bytes.NewReader([]byte("abc")) },
		"offset":       func() io.Reader { r := strings.NewReader("abcdef"); r.Seek(2, io.SeekStart); return r },
		"empty bytes":  func() io.Reader { return bytes.NewReader(nil) },
		"nil":          func() io.Reader { return nil },
		"no body":      func() io.Reader { return http.NoBody },
		"non-seekable": func() io.Reader { return nonSeekable{strings.NewReader("abc")} },
		"len zero":     func() io.Reader { return bytes.NewBuffer(nil) },
		"seek failure": func() io.Reader { return badSeeker{strings.NewReader("abc")} },
	}

	for name, reader := range cases {
		t.Run(name, func(t *testing.T) {
			want, wantErr := NewStackRequest().(*Request).SetStream(reader())

			got := NewStackRequest().(*Request)
			hr := got.Request
			gotErr := got.SetStreamNoClone(reader())

			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("error mismatch: SetStream %v, in place %v", wantErr, gotErr)
			}
			if wantErr != nil {
				return
			}
			if got.Request != hr {
				t.Errorf("expected http.Request to be kept")
			}
			if got.ContentLength != want.ContentLength {
				t.Errorf("ContentLength %d, want %d", got.ContentLength, want.ContentLength)
			}
			if got.isStreamSeekable != want.isStreamSeekable || got.streamStartPos != want.streamStartPos {
				t.Errorf("seekable %v start %d, want %v %d",
					got.isStreamSeekable, got.streamStartPos, want.isStreamSeekable, want.streamStartPos)
			}
			if (got.stream == nil) != (want.stream == nil) {
				t.Errorf("stream nil %v, want %v", got.stream == nil, want.stream == nil)
			}
		})
	}
}

func TestSetStreamLeavesOriginal(t *testing.T) {
	r := NewStackRequest().(*Request)
	rc, err := r.SetStream(strings.NewReader("abc"))
	if err != nil {
		t.Fatal(err)
	}
	if rc == r || rc.Request == r.Request {
		t.Fatalf("expected a clone")
	}
	if r.stream != nil || r.ContentLength != -1 {
		t.Errorf("original modified: stream %v, ContentLength %d", r.stream, r.ContentLength)
	}
	if rc.ContentLength != 3 {
		t.Errorf("ContentLength %d", rc.ContentLength)
	}
}
