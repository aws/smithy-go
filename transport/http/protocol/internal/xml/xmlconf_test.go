package xml

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Run the W3C conformance documents through both tokenizers, see
// testdata/README.md.
func TestXMLConformanceSuite(t *testing.T) {
	var n int
	err := filepath.WalkDir("testdata/xmlconf", func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() || !strings.HasSuffix(path, ".xml") {
			return err
		}
		n++
		t.Run(path, func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			compareWithStdlib(t, data)
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no test cases found")
	}
}
