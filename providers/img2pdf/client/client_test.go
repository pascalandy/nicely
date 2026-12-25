package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/png"
	"os"
	"strings"
	"testing"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestPixels decodes the image of a real PDF and compares each pixel with the source.
func TestPixels(t *testing.T) {
	all, _, err := split(load(t, "plain.pdf.real"))
	if err != nil {
		t.Fatal(err)
	}
	var stored object
	for _, o := range all {
		if o.get("Subtype") == "/Image" {
			stored = o
		}
	}
	source := load(t, "wide.png")
	file := bytes.NewBuffer(append([]byte{}, source[:33]...))
	for _, chunk := range []struct {
		kind string
		data []byte
	}{{"IDAT", stored.stream}, {"IEND", nil}} {
		body := append([]byte(chunk.kind), chunk.data...)
		_ = binary.Write(file, binary.BigEndian, uint32(len(chunk.data)))
		file.Write(body)
		_ = binary.Write(file, binary.BigEndian, crc32.ChecksumIEEE(body))
	}
	got, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	want, err := png.Decode(bytes.NewReader(source))
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != want.Bounds() {
		t.Fatalf("bounds %v, want %v", got.Bounds(), want.Bounds())
	}
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			if got.At(x, y) != want.At(x, y) {
				t.Fatalf("pixel %d,%d differs", x, y)
			}
		}
	}
}

func TestReadPDF(t *testing.T) {
	raw := load(t, "two.pdf.real")
	sources := map[[32]byte]bool{sha256.Sum256(load(t, "photo.jpg")): true}
	d, err := readPDF(raw, sources)
	if err != nil {
		t.Fatal(err)
	}
	if d.Pages != 2 || d.Width != 40 || d.Height != 20 || d.Channels != 3 || d.Copied != 1 || !d.Dated || d.Boxes["crop"] != [2]float64{32, 16} {
		t.Fatalf("facts %+v", d)
	}
	l := layout{flags: map[string]string{
		"title": `Été (日本) \ 1`, "keywords": "a,b", "creationdate": "2020-01-02T03:04:05", "viewer-panes": "thumbs",
		"viewer-initial-page": "2", "viewer-magnification": "1.5", "viewer-page-layout": "single", "viewer-fit-window": "true",
	}}
	if set, err := l.applied(d); err != nil || len(set) != len(l.flags) {
		t.Fatalf("settings %v, %v", set, err)
	}
	for name, value := range map[string]string{
		"title": "Other", "author": "A", "creationdate": "2020-01-02", "viewer-panes": "outlines", "viewer-initial-page": "1",
		"viewer-magnification": "fit", "viewer-page-layout": "onecolumn", "viewer-fullscreen": "true",
	} {
		if _, err := (layout{flags: map[string]string{name: value}}).applied(d); err == nil {
			t.Errorf("--%s %s passed", name, value)
		}
	}
	for cut := 1; cut < len(raw)-1; cut += 7 {
		if _, err := readPDF(raw[:cut], sources); err == nil {
			t.Fatalf("a PDF of %d bytes passed", cut)
		}
	}
	wrong := bytes.Replace(raw, []byte("/DeviceRGB"), []byte("/DeviceGray"), 1)
	if _, err := readPDF(wrong, sources); err == nil {
		t.Error("a PDF with moved objects passed")
	}
	taller := bytes.Replace(raw, []byte("/Height 20"), []byte("/Height 21"), 1)
	if d, err := readPDF(taller, sources); err == nil || !d.badColor {
		t.Errorf("a PDF with missing rows gave %v", err)
	}
	if d, err := readPDF(load(t, "gray.pdf.real"), nil); err == nil || !d.badColor {
		t.Errorf("an RGB photo declared gray gave %v", err)
	}
}

func TestArchive(t *testing.T) {
	for name, want := range map[string]string{"archive.pdf.real": "", "jp2.pdf.real": "jpeg2000"} {
		raw := load(t, name)
		d, err := readPDF(raw, nil)
		if err != nil {
			t.Fatal(name, err)
		}
		var bad *ArchiveError
		if err := d.checkArchive(raw); want == "" && err != nil || want != "" && (!errors.As(err, &bad) || bad.Cause != want) {
			t.Errorf("%s gave %v", name, err)
		}
	}
	raw := load(t, "plain.pdf.real")
	d, err := readPDF(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.checkArchive(raw); err == nil {
		t.Error("a plain PDF passed as PDF/A")
	}
	if checkProfile("testdata/srgb.icc") != nil || checkProfile("testdata/v4.icc") == nil || checkProfile("testdata/wide.png") == nil {
		t.Error("a profile got the wrong answer")
	}
}

// TestCutImages cuts each image at every byte. No cut image can pass.
func TestCutImages(t *testing.T) {
	for name, complete := range map[string]func([]byte) bool{
		"photo.jpg": func(b []byte) bool { return readJPEG(b).complete },
		"gray.jp2":  func(b []byte) bool { return readJPEG2000(b) > 0 },
		"three.gif": completeGIF,
	} {
		data := load(t, name)
		if !complete(data) {
			t.Errorf("%s is refused", name)
		}
		for cut := range len(data) {
			if complete(data[:cut]) {
				t.Fatalf("%s passes with %d of %d bytes", name, cut, len(data))
			}
		}
	}
	if !readJPEG(append(load(t, "photo.jpg"), "trailing data"...)).complete {
		t.Error("data after the end of a JPEG is refused")
	}
	if !animated(load(t, "moving.png")) || animated(load(t, "wide.png")) {
		t.Error("the animation is misread")
	}
}

func TestSizes(t *testing.T) {
	for value, want := range map[string][2]float64{
		"72": {72, 0}, "1inx": {72, 0}, "x2.54cm": {0, 72}, "10x20^T": {20, 10}, "LETTER": {612, 792}, "25.4mmx1in": {72, 72},
	} {
		if got, ok := parseSize(value, false); !ok || !near(got[0], want[0]) || !near(got[1], want[1]) {
			t.Errorf("%s gave %v %v", value, got, ok)
		}
	}
	for _, value := range []string{"", "x", "^T", "0", "0x5", "-1", "1e3", "nan", "300dpi", "50%", "A4x20", "1x2x3", "1000001"} {
		if got, ok := parseSize(value, false); ok {
			t.Errorf("%q gave %v", value, got)
		}
	}
	for value, want := range map[string]bool{"300dpi": true, "50%": true, "0dpi": false, "0%": false, "dpi": false} {
		if _, ok := parseSize(value, true); ok != want {
			t.Errorf("image size %q gave %v", value, ok)
		}
	}
}

func TestErrorMap(t *testing.T) {
	for _, rule := range stderrRules {
		err := mapStderr([]byte("a warning\n" + rule.start + " more\n"))
		var bad *ImageError
		var usage *InvalidError
		if rule.image && (!errors.As(err, &bad) || bad.Cause != rule.hint) || !rule.image && (!errors.As(err, &usage) || usage.Hint != rule.hint) {
			t.Errorf("%q gave %v", rule.start, err)
		}
	}
	record, err := os.ReadFile("../sources/img2pdf-experiments.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range stderrRules {
		if !strings.Contains(string(record), "stderr: "+rule.start) {
			t.Errorf("no experiment shows %q", rule.start)
		}
	}
	var usage *InvalidError
	var bad *ImageError
	if err := mapStderr([]byte("error: division by zero\n")); errors.As(err, &usage) || errors.As(err, &bad) {
		t.Errorf("an unknown error gave %v", err)
	}
}
