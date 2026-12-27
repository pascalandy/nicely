package client

import (
	"bytes"
	"compress/zlib"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestSlideArchive(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"slide.001.png", "slide.002.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dest := filepath.Join(dir, "all.zip")
	n, err := pack(dir, "png", dest)
	if err != nil || n != 2 {
		t.Fatalf("pack: %d %v", n, err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	r := request{verb: "images", ext: "png"}
	if err = r.validate(data, n); err != nil {
		t.Fatal(err)
	}
	if r.validate(append(data, 0), n) == nil || r.validate(data, 1) == nil {
		t.Fatal("accepted damaged archive or incorrect count")
	}
}

func TestRejectMalformed(t *testing.T) {
	for _, ext := range []string{"pdf", "html", "png", "jpeg", "pptx", "txt"} {
		r := request{ext: ext}
		if r.validate([]byte{0xff, 0}, 1) == nil {
			t.Errorf("accepted malformed %s", ext)
		}
	}
}

func TestRemoteTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.css")
	if err := os.WriteFile(path, []byte("@import 'https://example.com/style.css';"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(provider.Call{Path: "marpcli theme", Args: []string{path, path + ".html", path}}); err == nil {
		t.Fatal("accepted remote theme")
	}
}

func TestCompressedPage(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("/Type /ObjStm\n>>\nstream\n")
	w := zlib.NewWriter(&b)
	if _, err := w.Write([]byte("<< /Type /Page >>")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !hasPage(b.Bytes()) {
		t.Fatal("compressed page not found")
	}
}

func TestPageDictionary(t *testing.T) {
	r := request{verb: "annotated", ext: "pdf"}
	for _, typ := range []string{"Pages", "PageTree", "Page1"} {
		if r.validate([]byte("%PDF-1.7\n<< /Type /"+typ+" /Count 0 /Kids [] >>\n%%EOF"), 1) == nil {
			t.Errorf("accepted %s", typ)
		}
	}
	if r.validate([]byte("%PDF-1.7\n<< /Type /Page>>\n%%EOF"), 1) != nil {
		t.Error("a slide without notes needs no annotations")
	}
}

func TestRenderingOptions(t *testing.T) {
	for _, tc := range []struct {
		r    request
		want []string
	}{
		{request{verb: "annotated"}, []string{"--pdf", "--pdf-notes", "--pdf-outlines"}},
		{request{verb: "theme", option: "gaia"}, []string{"--theme", "gaia"}},
		{request{verb: "images", ext: "jpeg"}, []string{"--images", "jpeg"}},
		{request{verb: "images", ext: "png"}, []string{"--images", "png"}},
	} {
		args, err := tc.r.arguments("deck.md", "out")
		if err != nil || len(args) < 5 || !slices.Equal(args[5:], tc.want) {
			t.Errorf("got %v %v, want %v", args, err, tc.want)
		}
	}
}

func TestResolvedResources(t *testing.T) {
	for _, doc := range []string{
		`<section data-background-image="https://example.com/p">`, `<img src="missing.png">`, `<img src="//example.com/p">`, `<img src="file:///photo.jpg">`,
		`<img src="https&#58;//example.com/x">`, `<link href="local.css">`, `<style>@import 'local';</style>`,
		`<section style="background-image:url(&quot;photo.jpg&quot;)">`, `<style>p{background:URL(//example.com)}</style>`,
	} {
		if !externalResource([]byte(doc)) {
			t.Errorf("missed %s", doc)
		}
	}
	for _, doc := range []string{
		`<code>// http: https: &amp;# url(x) @import &lt;img src="foo"&gt;</code>`,
		`<a href="https://example.com">a link</a>`, `<img src="data:image/png;base64,AAAA">`,
		`<style>/* url(foo) */p{background:url(#here);content:"url(foo)"}</style>`,
	} {
		if externalResource([]byte(doc)) {
			t.Errorf("blocked %s", doc)
		}
	}
}

func TestGaiaFonts(t *testing.T) {
	doc := []byte("<style>" + gaiaFonts + "section{font-family:Lato,sans-serif}</style><code>" + gaiaFonts + "</code>")
	got := localFonts(doc)
	if externalResource(got) || !bytes.Contains(got, []byte("font-family:Lato,sans-serif")) || bytes.Count(got, []byte(gaiaFonts)) != 1 {
		t.Fatal(string(got))
	}
}

func TestBuiltinShadow(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("gaia", []byte("# Shadow"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prepare(provider.Call{Path: "marpcli theme", Args: []string{"gaia", "out", "gaia"}}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}
