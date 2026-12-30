package client

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestQtPageTree(t *testing.T) {
	var doc, table bytes.Buffer
	doc.WriteString("%PDF-1.4\n")
	table.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for i, body := range []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Count 1/Kids 4 0 R>>", "<</Type/Page/MediaBox[0 0 100 100]/Parent 2 0 R>>", "[ 3 0 R]"} {
		fmt.Fprintf(&table, "%010d 00000 n \n", doc.Len())
		fmt.Fprintf(&doc, "%d 0 obj%s\nendobj\n", i+1, body)
	}
	fmt.Fprintf(&table, "trailer\n<</Root 1 0 R/Size 5>>\nstartxref\n%d\n%%%%EOF\n", doc.Len())
	doc.Write(table.Bytes())
	if !validPDF(doc.Bytes()) {
		t.Fatal("valid indirect Kids array refused")
	}
	for _, bad := range []string{strings.Replace(doc.String(), "[ 3 0 R]", "[ 8 0 R]", 1), strings.Replace(doc.String(), "/Kids 4", "/Kids 9", 1), strings.Replace(doc.String(), "0000000009", "0000000008", 1)} {
		if validPDF([]byte(bad)) {
			t.Fatal("damaged Qt page tree accepted")
		}
	}
}

func TestPrivateTitle(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, entry := range [][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/", ""},
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="BOOK.OPF"/></rootfiles></container>`},
		{"BOOK.OPF", `<package><manifest><item id="p" media-type="application/xhtml+xml" href="page.HTM"/></manifest><spine><itemref idref="p"/></spine></package>`},
		{"page.HTM", `<html><head><title>/tmp/a'b&quot;&amp;&lt;&gt;/été &amp; a'b.pdf</title></head><body>Orange lighthouse /tmp/a'b&quot;&amp;&lt;&gt;/</body></html>`},
	} {
		f, err := w.CreateHeader(&zip.FileHeader{Name: entry[0], Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if entry[1] != "" {
			if _, err = f.Write([]byte(entry[1])); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := cleanTitles(buf.Bytes(), `/tmp/a'b"&<>`)
	if err != nil {
		t.Fatal(err)
	}
	files, ok := members(b)
	if !ok || string(files["page.HTM"]) != "<html><head><title>été &amp; a&#39;b.pdf</title></head><body>Orange lighthouse /tmp/a'b&quot;&amp;&lt;&gt;/</body></html>" {
		t.Fatal("title or content mismatch")
	}
}

func TestChapterMarkup(t *testing.T) {
	for _, tc := range []struct {
		media, doc string
		valid      bool
	}{
		{"application/xhtml+xml", "<html><body>Hello&nbsp;world&mdash;&copy;&ldquo;<br/></body></html>", true},
		{"text/html", `<!DOCTYPE html><html><head><meta charset="utf-8"><link href="x"></head><body>A<br>B<hr><img alt=">"><br/>C&nbsp;</body></html>`, true},
		{"application/xhtml+xml", "<html><body>A<br>B</body></html>", false},
		{"application/xhtml+xml", "<html><body>A&unknown;</body></html>", false},
		{"text/html", "<html><body>A<br></html>", false},
		{"text/html", "<html><body>A<br></body>", false},
		{"text/html", "<html><body><p>A<br></body></html>", false},
		{"text/html", "<html><body> </body></html>", false},
		{"text/html", "<html><body>A</body></html>junk", false},
	} {
		if validChapter([]byte(tc.doc), tc.media) != tc.valid {
			t.Errorf("%s: %s", tc.media, tc.doc)
		}
	}
	if decode([]byte("<package>&nbsp;</package>"), &bookPackage{}) || decode([]byte("<container>&copy;</container>"), &container{}) {
		t.Fatal("chapter entities accepted in metadata")
	}
}
