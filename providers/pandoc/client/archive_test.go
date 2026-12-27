package client

import (
	"bytes"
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
