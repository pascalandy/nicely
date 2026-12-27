package client

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBundle(t *testing.T) {
	for _, s := range []string{"../file", "/file", "a/../b", "a//b", "a:b", "a\\b", "."} {
		if safeName(s) {
			t.Fatal(s)
		}
	}
	for _, raw := range []string{`[]`, `[{"name":"a","mime":"x","hex":"00"},{"name":"A","mime":"x","hex":"ff"}]`, `[{"name":"a","mime":"x","hex":"x"}]`} {
		if _, ok := bundle([]byte(raw)); ok {
			t.Fatal(raw)
		}
	}
	b, ok := bundle([]byte(`[{"name":"media/a","mime":"x","hex":"00"},{"name":"media/b","mime":"x","hex":"01"}]`))
	if !ok {
		t.Fatal("bundle")
	}
	if n, err := validate("media", b); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	corrupt := bytes.Clone(b)
	corrupt[38] ^= 1
	for _, bad := range [][]byte{b[:len(b)-1], append(bytes.Clone(b), 0), corrupt} {
		if _, err := validate("media", bad); err == nil {
			t.Fatal("accepted damaged zip")
		}
	}
	for _, format := range []string{"docx", "odt", "pptx", "epub", "chunkedhtml", "pdf"} {
		if _, err := validate(format, b); err == nil {
			t.Fatal(format)
		}
	}
}

func TestDocumentBoundary(t *testing.T) {
	for _, s := range []string{"RawBlock", "RawInline", "Image", "Link", "Math", "Unknown"} {
		if safeDocument([]byte(`{"pandoc-api-version":[1],"meta":{},"blocks":[{"t":"Para","c":[{"t":"` + s + `"}]}]}`)) {
			t.Fatal(s)
		}
	}
	if safeDocument([]byte(`{"pandoc-api-version":[1],"meta":{"header-includes":{}},"blocks":[]}`)) {
		t.Fatal("metadata")
	}
}

func TestZIPIntegrity(t *testing.T) {
	b, ok := bundle([]byte(`[{"name":"a","mime":"x","hex":"01234567"}]`))
	if !ok {
		t.Fatal("fixture")
	}
	cd := bytes.Index(b, []byte("PK\x01\x02"))
	desc := bytes.Index(b, []byte("PK\x07\x08"))
	for _, offset := range []int{14, 18, 22, 31, desc + 4, desc + 8, desc + 12, cd + 16, cd + 20, cd + 24, cd + 42, len(b) - 12, len(b) - 10, len(b) - 6} {
		bad := bytes.Clone(b)
		bad[offset] ^= 1
		if _, err := checkZIP(bad, nil); err == nil {
			t.Fatal("input", offset)
		}
		if _, err := validate("media", bad); err == nil {
			t.Fatal("output", offset)
		}
	}
	for i := range b {
		if _, err := checkZIP(b[:i], nil); err == nil {
			t.Fatal("cut", i)
		}
	}
	// Remove the optional signature and adjust the central directory offset.
	unsigned := append(bytes.Clone(b[:desc]), b[desc+4:]...)
	le.PutUint32(unsigned[len(unsigned)-6:], uint32(cd-4))
	if _, err := checkZIP(unsigned, nil); err != nil {
		t.Fatal(err)
	}
	for _, field := range []int{0, 4, 8} {
		bad := bytes.Clone(b)
		for _, pos := range []int{14, desc + 4, cd + 16} {
			le.PutUint32(bad[pos+field:], 0)
		}
		if _, err := checkZIP(bad, nil); err == nil {
			t.Fatal("false zero", field)
		}
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range []string{"folder/", "folder/doc"} {
		if _, err := w.Create(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := checkZIP(buf.Bytes(), nil); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}

func TestArchiveInputs(t *testing.T) {
	dir := t.TempDir()
	b, ok := bundle([]byte(`[{"name":"entry","mime":"x","hex":"01234567"}]`))
	if !ok {
		t.Fatal("fixture")
	}
	src := filepath.Join(dir, "input")
	for _, from := range []string{"docx+styles", "odt", "pptx", "xlsx", "epub"} {
		if err := os.WriteFile(src, b, 0o600); err != nil {
			t.Fatal(err)
		}
		path, err := snapshot(dir, src, from)
		if err != nil || path == src {
			t.Fatal(from, path, err)
		}
		if err := os.WriteFile(src, b[:30], 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := snapshot(dir, src, from); err == nil {
			t.Fatal("accepted truncated", from)
		}
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, b) {
			t.Fatal("snapshot changed", from, err)
		}
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry(b, 0, z.File[0], 3); err == nil {
		t.Fatal("exceeded remaining budget")
	}
}
