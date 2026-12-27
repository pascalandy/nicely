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
	if err := publishFiles(t.Context(), []platform.FileOutput{out}, [][]byte{[]byte("ours")}); !errors.Is(err, ErrConflict) {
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
	if err := publishFiles(t.Context(), []platform.FileOutput{out}, [][]byte{nil}); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out.Path); err != nil || string(b) != "other" {
		t.Fatal(err)
	}
}

func TestSidecarChangedAfterLastPreflight(t *testing.T) {
	for _, text := range []string{"", "new transcript"} {
		d := t.TempDir()
		pdf, side := d+"/doc.pdf", d+"/doc.txt"
		for _, path := range []string{pdf, side} {
			if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		ctx, err := platform.PrepareOutputs(t.Context(), []string{pdf, side})
		if err != nil {
			t.Fatal(err)
		}
		files := []platform.FileOutput{{Path: pdf, Replace: true}, {Path: side, Replace: true}}
		if err := os.WriteFile(side, []byte("other writer"), 0o600); err != nil {
			t.Fatal(err)
		}
		err = publishFiles(ctx, files, [][]byte{[]byte("new PDF"), []byte(text)})
		if !errors.Is(err, ErrConflict) {
			t.Errorf("expected conflict, got %v", err)
		}
		for path, want := range map[string]string{pdf: "original", side: "other writer"} {
			if b, e := os.ReadFile(path); e != nil || string(b) != want {
				t.Errorf("%s: %q %v", path, b, e)
			}
		}
	}
}
