package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPDFBoundary(t *testing.T) {
	const good = "%PDF-1.7\nxref\nstartxref\n9\n%%EOF\n"
	if !validPDF([]byte(good)) {
		t.Fatal("rejected cross-reference table")
	}
	for _, raw := range []string{"", good[:len(good)-3], good + "junk", "%PDF-1.7\nxref\nstartxref\n200\n%%EOF"} {
		if validPDF([]byte(raw)) {
			t.Fatalf("accepted %q", raw)
		}
	}
}

func TestMetadata(t *testing.T) {
	raw := []byte(`<rdf:RDF><dc:title><rdf:Alt><rdf:li>A &amp; B</rdf:li></rdf:Alt></dc:title><pdfaid:part>3</pdfaid:part></rdf:RDF>`)
	flags := map[string]string{"title": "A & B", "output-type": "pdfa-3"}
	if part, n, err := inspectXMP(raw, flags); err != nil || part != 3 || n != 1 {
		t.Fatal(part, n, err)
	}
	for k, v := range map[string]string{"author": "A & B", "output-type": "pdfa-1", "title": "other"} {
		if _, _, err := inspectXMP(raw, map[string]string{k: v}); err == nil {
			t.Fatal(k)
		}
	}
}

func TestCompetingWriter(t *testing.T) {
	out := platform.FileOutput{Path: filepath.Join(t.TempDir(), "result.pdf")}
	if err := out.Check(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out.Path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publish(out, []byte("ours")); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(out.Path); err != nil || string(data) != "other" {
		t.Fatal(err)
	}
}

func TestLastPacket(t *testing.T) {
	raw := []byte("<rdf:RDF><dc:title>old</dc:title></rdf:RDF><rdf:RDF><dc:title>new</dc:title></rdf:RDF>")
	if _, _, err := inspectXMP(raw, map[string]string{"title": "new"}); err != nil {
		t.Fatal(err)
	}
}

func TestEmptyConflict(t *testing.T) {
	out := platform.FileOutput{Path: filepath.Join(t.TempDir(), "words.txt")}
	if err := os.WriteFile(out.Path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publish(out, nil); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out.Path); err != nil || string(b) != "other" {
		t.Fatal(err)
	}
}
