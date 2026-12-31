package httpbinding

import (
	"net/http"
	"net/url"
	"testing"
)

func BenchmarkEncoderSetURI(b *testing.B) {
	header := http.Header{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e, err := NewEncoder("/{Bucket}/{Key+}", "x-id=PutObject", header)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.SetURI("Bucket").String("test-bucket"); err != nil {
			b.Fatal(err)
		}
		if err := e.SetURI("Key").String("test-key"); err != nil {
			b.Fatal(err)
		}
		req := &http.Request{URL: &url.URL{}}
		if _, err := e.Encode(req); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncoderSetURIManyHeaders(b *testing.B) {
	header := http.Header{}
	names := []string{
		"X-Amz-Acl", "Cache-Control", "X-Amz-Checksum-Algorithm", "Content-Disposition",
		"Content-Encoding", "Content-Language", "Content-Type", "X-Amz-Copy-Source",
		"X-Amz-Copy-Source-If-Match", "X-Amz-Copy-Source-If-Modified-Since",
		"X-Amz-Copy-Source-If-None-Match", "X-Amz-Copy-Source-If-Unmodified-Since",
		"Expires", "X-Amz-Grant-Full-Control", "X-Amz-Grant-Read", "X-Amz-Grant-Read-Acp",
		"X-Amz-Grant-Write-Acp", "X-Amz-Metadata-Directive", "X-Amz-Tagging-Directive",
		"X-Amz-Server-Side-Encryption", "X-Amz-Storage-Class",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e, err := NewEncoder("/{Bucket}/{Key+}", "x-id=CopyObject", header)
		if err != nil {
			b.Fatal(err)
		}
		if err := e.SetURI("Bucket").String("dest-bucket"); err != nil {
			b.Fatal(err)
		}
		if err := e.SetURI("Key").String("dest-key"); err != nil {
			b.Fatal(err)
		}
		for _, n := range names {
			e.SetHeader(n).String("value")
		}
		req := &http.Request{URL: &url.URL{}}
		if _, err := e.Encode(req); err != nil {
			b.Fatal(err)
		}
	}
}

func TestEncoderPathsDoNotOverlap(t *testing.T) {
	cases := map[string]struct {
		path, rawPath string
		labels        [][2]string
		wantPath      string
		wantRawPath   string
	}{
		"grows past capacity": {
			path:        "/{Bucket}/{Key+}",
			rawPath:     "/{Bucket}/{Key+}",
			labels:      [][2]string{{"Bucket", "a-bucket-name-that-is-long"}, {"Key", "a key/with spaces/and more"}},
			wantPath:    "/a-bucket-name-that-is-long/a key/with spaces/and more",
			wantRawPath: "/a-bucket-name-that-is-long/a%20key/with%20spaces/and%20more",
		},
		"raw path longer than path": {
			path:        "/p/{A}",
			rawPath:     "/raw%2Fprefix/{A}",
			labels:      [][2]string{{"A", "x y"}},
			wantPath:    "/p/x y",
			wantRawPath: "/raw%2Fprefix/x%20y",
		},
		"shrinks": {
			path:        "/{LongLabelName}/{Other}",
			rawPath:     "/{LongLabelName}/{Other}",
			labels:      [][2]string{{"LongLabelName", "a"}, {"Other", "b"}},
			wantPath:    "/a/b",
			wantRawPath: "/a/b",
		},
		"empty": {
			wantPath:    "",
			wantRawPath: "",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e, err := NewEncoderWithRawPath(c.path, c.rawPath, "", http.Header{})
			if err != nil {
				t.Fatal(err)
			}
			for _, l := range c.labels {
				if err := e.SetURI(l[0]).String(l[1]); err != nil {
					t.Fatal(err)
				}
			}
			req, err := e.Encode(&http.Request{URL: &url.URL{}})
			if err != nil {
				t.Fatal(err)
			}
			if req.URL.Path != c.wantPath {
				t.Errorf("path: want %q, got %q", c.wantPath, req.URL.Path)
			}
			if req.URL.RawPath != c.wantRawPath {
				t.Errorf("raw path: want %q, got %q", c.wantRawPath, req.URL.RawPath)
			}
		})
	}
}
