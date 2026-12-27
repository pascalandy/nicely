package client

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestPackageBoundaries(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if err := z.SetComment("legitimate comment"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"[Content_Types].xml", "word/document.xml"} {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, "<document/>"); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	good := buf.Bytes()
	if err := verifyOutput(bytes.NewReader(good), "docx"); err != nil {
		t.Fatal(err)
	}
	if validOutput(good, "xlsx") {
		t.Fatal("accepted a document as a workbook")
	}
	for name, b := range map[string][]byte{
		"header": append([]byte("BROKEN"), good[6:]...),
		"cut":    good[:len(good)-1],
		"extra":  append(bytes.Clone(good), '!'),
		"text":   []byte("Orchard"),
	} {
		if err := verifyOutput(bytes.NewReader(b), "docx"); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
