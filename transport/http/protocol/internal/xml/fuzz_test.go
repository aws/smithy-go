package xml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stdlibTokens renders the token stream of a strict encoding/xml.Decoder,
// ending with the error that stopped it.
func stdlibTokens(b []byte) []string {
	d := xml.NewDecoder(bytes.NewReader(b))
	var out []string
	for {
		tok, err := d.Token()
		if err != nil {
			return append(out, renderError(err))
		}
		switch t := tok.(type) {
		case xml.StartElement:
			s := fmt.Sprintf("start %q", t.Name.Local)
			for _, a := range t.Attr {
				s += fmt.Sprintf(" %q=%q", a.Name.Local, a.Value)
			}
			out = append(out, s)
		case xml.EndElement:
			out = append(out, fmt.Sprintf("end %q", t.Name.Local))
		case xml.CharData:
			out = append(out, fmt.Sprintf("text %q", []byte(t)))
		default:
			out = append(out, fmt.Sprintf("%T", t))
		}
	}
}

func scannerTokens(b []byte) []string {
	var s scanner
	s.reset(b)
	var out []string
	for {
		kind, err := s.next()
		if err != nil {
			return append(out, renderError(err))
		}
		switch kind {
		case tokStart:
			v := fmt.Sprintf("start %q", s.local)
			for _, a := range s.attrs {
				v += fmt.Sprintf(" %q=%q", a.local, a.value)
			}
			out = append(out, v)
		case tokEnd:
			out = append(out, fmt.Sprintf("end %q", s.local))
		case tokText:
			out = append(out, fmt.Sprintf("text %q", s.text))
		default:
			out = append(out, kind.String())
		}
	}
}

// Errors must agree in type. Their wording is not compared: Decoder's line
// numbers and messages are not behavior anything depends on.
func renderError(err error) string {
	var serr *xml.SyntaxError
	switch {
	case err == io.EOF:
		return "EOF"
	case errors.As(err, &serr):
		return "syntax error"
	default:
		return "error"
	}
}

func compareWithStdlib(t *testing.T, b []byte) {
	t.Helper()
	want, got := stdlibTokens(b), scannerTokens(b)
	if w, g := strings.Join(want, "\n"), strings.Join(got, "\n"); w != g {
		t.Errorf("token mismatch\ninput: %q\nstdlib:\n%s\nours:\n%s", b, w, g)
	}
}

// FuzzScanner checks that the scanner doesn't crash or loop on arbitrary input.
func FuzzScanner(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, b []byte) {
		var s scanner
		s.reset(b)
		for n := 0; ; n++ {
			if _, err := s.next(); err != nil {
				return
			}
			if n > 2*len(b)+1 {
				t.Fatalf("no progress on %q", b)
			}
		}
	})
}

// FuzzScannerDifferential compares our token stream against encoding/xml. Any
// difference in the tokens, or in how the stream ends, is a bug.
func FuzzScannerDifferential(f *testing.F) {
	addSeeds(f)
	f.Fuzz(compareWithStdlib)
}

func addSeeds(f *testing.F) {
	for _, seed := range fuzzSeeds {
		f.Add([]byte(seed))
	}
	// the small conformance documents cover markup the seeds above don't
	paths, err := filepath.Glob("testdata/xmlconf/*/*/*.xml")
	if err != nil {
		f.Fatal(err)
	}
	more, err := filepath.Glob("testdata/xmlconf/*/*/*/*.xml")
	if err != nil {
		f.Fatal(err)
	}
	for _, path := range append(paths, more...) {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}
		if len(data) <= 1024 {
			f.Add(data)
		}
	}
}

var fuzzSeeds = []string{
	``, ` `, `text`, "\ufeff<a/>",
	`<a/>`, `<a></a>`, `<a>b</a>`, `<a><b c="d" e='f'>g</b></a>`,
	`<?xml version="1.0" encoding="UTF-8"?><a xmlns="urn:x"/>`,
	`<?xml version="1.1"?><a/>`, `<?xml encoding="latin1"?><a/>`, `<?xml encoding='Utf-8'?><a/>`,
	`<p:a xmlns:p="u" p:b="c"></p:a>`, `<p:a></q:a>`, `<a></b>`, `</a>`, `<a>`, `<a`, `<a b`,
	`<a:b:c/>`, `<:a></:a>`, `<a:></a:>`, `<1a/>`, `<-a/>`, `<é>ü</é>`, "<a\u00b7/>", "<\u00b7/>",
	`<a b=c/>`, `<a b/>`, `<a b="<"/>`, `<a b="]]>"/>`, `<a b="1"c="2"/>`, `<a / >`, `<a//>`,
	`<a>&lt;&gt;&amp;&apos;&quot;</a>`, `<a>&#65;&#x41;&#X41;&#0;&#xD800;&#x110000;&#;&#x;</a>`,
	`<a>&nbsp;</a>`, `<a>&;</a>`, `<a>&amp</a>`, `<a>& b</a>`, `<a b="&amp;"/>`, `<a>&é;</a>`,
	"<a>1\r\n2\r3\n\r4\r</a>", "<a b=\"\r\n\"/>", "<a>\r&#10;</a>", "<a><![CDATA[\r\n]]></a>",
	`<a><![CDATA[<b>&amp;]]]></a>`, `<a><![CDATA[]]></a>`, `<a><![CDATA[x</a>`, `<![CDAT`, `<a>]]></a>`,
	`<a>]]&gt;</a>`, `<a>]&#93;></a>`,
	`<!-- c --><a/>`, `<!----><a/>`, `<!---><a/>`, `<!-- -- --><a/>`, `<!- x -->`,
	`<!DOCTYPE a [<!ENTITY b "c>">]><a/>`, `<!DOCTYPE a [<!-- > -->]><a/>`, `<!>x>`, `<!"><a/>`, `<!x <!-y>>`,
	`<?p?><a/>`, `<?p ??>`, `<??>`,
	"<a>\x00</a>", "<a>\x0b</a>", "<a>\xff</a>", "<a>\ufffe</a>", "<\xff/>",
}
