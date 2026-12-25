package client

import (
	"bytes"
	"image"
	"image/color/palette"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func pictures(t *testing.T) map[string][]byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 9, 9), palette.Plan9)
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7)
	}
	var a, b, c bytes.Buffer
	if png.Encode(&a, img) != nil || jpeg.Encode(&b, img, nil) != nil || gif.Encode(&c, img, nil) != nil {
		t.Fatal("no picture")
	}
	return map[string][]byte{"png": a.Bytes(), "jpg": b.Bytes(), "gif": c.Bytes()}
}

func TestDamaged(t *testing.T) {
	for name, raw := range pictures(t) {
		if damaged(raw) || damaged(append(bytes.Clone(raw), "\x00\n"...)) {
			t.Errorf("a whole %s is damaged", name)
		}
		for n := 8; n < len(raw); n++ {
			// The byte before a cut can look like the end mark of a GIF.
			if !damaged(raw[:n]) && (name != "gif" || raw[n-1] != ';') {
				t.Errorf("a %s cut at %d of %d passes", name, n, len(raw))
			}
		}
	}
	raw := pictures(t)["jpg"]
	preview := append([]byte("\xff\xd8\xff\xe1\x00\x06\xff\xd8\xff\xd9"), raw[2:]...)
	if damaged(preview) || !damaged(preview[:len(preview)-2]) {
		t.Error("the preview in a JPEG hides its end")
	}
	flipped := pictures(t)["png"]
	flipped[len(flipped)/2] ^= 1
	if !damaged(flipped) || damaged([]byte("II*\x00")) || damaged(nil) {
		t.Error("wrong result for a changed PNG or another format")
	}
}

func TestDamagedImages(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if err := os.Mkdir(filepath.Join(dir, "css"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, raw := range pictures(t) {
		write("whole."+name, string(raw))
		write("cut (1)."+name, string(raw[:len(raw)-4]))
	}
	write("css/a.css", "@import 'b.css'; p{background:url( '../cut%20(1).png' )}")
	write("css/b.css", "@import url(a.css); p{background:url(../whole.gif)}")
	user := write("user.css", `li{list-style:url("cut (1).gif")}`)
	for text, want := range map[string]int{
		"<img src=whole.png><IMG SRC='whole.jpg'>":                                 0,
		`<img src="cut (1).png"><img src="cut%20(1).png"><img src='cut (1).jpg'>`:  2,
		`<img src="file://` + dir + `/cut%20(1).png">`:                             1,
		`<object data="cut (1).gif"></object>`:                                     1,
		"<link rel=stylesheet href=css/a.css>":                                     1,
		"<style>@import url('css/b.css');</style>":                                 1,
		`<p>/tmp/* </p><img src="cut (1).png"><style>/* x */</style>`:              1,
		`<a href="cut (1).png">x</a><!-- <img src="cut (1).png"> -->`:              0,
		`<img src=none.png><img src=css><img src="http://a/cut%20(1).png"><p src>`: 0,
	} {
		page := write("page.html", text)
		if got := damagedImages(page, nil); len(got) != want {
			t.Errorf("%s: %s, want %d", text, got, want)
		}
		if got := damagedImages(page, []string{user}); want == 0 && len(got) != 1 {
			t.Errorf("%s with a stylesheet: %s", text, got)
		}
	}
}

func TestStylesheetBehindLink(t *testing.T) {
	t.Chdir(t.TempDir())
	raw := pictures(t)["png"]
	if os.MkdirAll("real/deep", 0o700) != nil || os.Symlink("real/deep", "link") != nil || os.WriteFile("real/cut.png", raw[:40], 0o600) != nil ||
		os.WriteFile("real/a.css", []byte("p{background:url(cut.png)}"), 0o600) != nil || os.WriteFile("page.html", []byte("<p>"), 0o600) != nil {
		t.Fatal("no files")
	}
	if got := damagedImages("page.html", []string{"link/../a.css"}); len(got) != 1 {
		t.Errorf("%s", got)
	}
}

func TestCountSilent(t *testing.T) {
	log := []byte("ERROR: Failed to load image at 'file:///d/a%20%C3%A9.png': \nWARNING: 'file:///d/b.png'\n")
	if got := countSilent(log, []string{"/d/a é.png", "/d/b.png", "/d/a"}); got != 2 {
		t.Error(got)
	}
	if got := countSilent(nil, nil); got != 0 {
		t.Error(got)
	}
}
