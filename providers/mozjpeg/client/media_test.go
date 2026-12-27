package client

import (
	"bufio"
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestImageBoundaries(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	var p, j bytes.Buffer
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	jpegData := j.Bytes()
	// Embedded EOI bytes in a comment are not the end of the JPEG.
	withComment := append([]byte{255, 216, 255, 254, 0, 4, 255, 217}, jpegData[2:]...)
	if _, err := decodeJPEG(bytes.NewReader(withComment)); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeJPEG(bytes.NewReader(append(withComment, 255, 217))); err == nil {
		t.Fatal("accepted second EOI")
	}
	tga := []byte{0, 0, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 0, 24, 0, 129, 1, 2, 3}
	for name, data := range map[string][]byte{
		"png":    p.Bytes(),
		"ascii":  []byte("P3\n# two pixels\n2 1\n255\n1 2 3 4 5 6\n"),
		"binary": []byte("P6\n2 1\n255\n\n# a b"),
		"targa":  tga,
		"footer": append(tga, []byte("\x00\x00\x00\x00\x00\x00\x00\x00TRUEVISION-XFILE.\x00")...),
	} {
		if b, ok := raster(bufio.NewReader(bytes.NewReader(data))); !ok || b != img.Bounds() {
			t.Fatalf("rejected %s", name)
		}
		if _, ok := raster(bufio.NewReader(bytes.NewReader(append(data, 42)))); ok {
			t.Fatalf("accepted trailer on %s", name)
		}
	}
}
