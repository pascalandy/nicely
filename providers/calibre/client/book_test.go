package client

import (
	"archive/zip"
	"bytes"
	"testing"
)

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
