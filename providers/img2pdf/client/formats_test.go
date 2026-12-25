package client

import (
	"bytes"
	"errors"
	"testing"
)

func wholePNG(b []byte) bool {
	if !bytes.HasPrefix(b, pngMagic) {
		return false
	}
	return readPNG(b).complete
}

func wholeTIFF(b []byte) bool { return tiffOrder(b) != nil && completeTIFF(b) }

func wholeJPEG(b []byte) bool {
	_, good := intactJPEG(b, true)
	return good
}

// TestCutImages cuts each image at every byte. No cut image can pass.
func TestCutImages(t *testing.T) {
	for name, complete := range map[string]func([]byte) bool{
		"photo.jpg": wholeJPEG, "gray.jp2": func(b []byte) bool { return readJPEG2000(b) > 0 },
		"three.gif": completeGIF, "wide.png": wholePNG, "pages.tif": wholeTIFF,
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
	if !wholeJPEG(append(load(t, "photo.jpg"), "trailing data"...)) || !wholePNG(append(load(t, "wide.png"), "trailing data"...)) {
		t.Error("data after the end of an image is refused")
	}
}

// TestDamagedImages reads files that img2pdf takes with exit 0.
func TestDamagedImages(t *testing.T) {
	if wholeJPEG(load(t, "hole.jpg")) {
		t.Error("a JPEG with half of its scan passes")
	}
	if wholePNG(load(t, "hole.png")) {
		t.Error("a PNG with a wrong checksum passes")
	}
	if readJPEG2000(load(t, "badpart.jp2")) != 0 || readJPEG2000(append(load(t, "gray.jp2"), 0, 0, 0, 32)) != 0 {
		t.Error("a JPEG 2000 file with a wrong length passes")
	}
	short := load(t, "gray.jp2")
	start := bytes.Index(short, j2kMagic)
	short = append(short[start:len(short)-80:len(short)-80], 0xff, 0xd9)
	if readJPEG2000(short) != 0 {
		t.Error("a JPEG 2000 codestream without its end passes")
	}
	pair := load(t, "stereo.mpo")
	if j, good := intactJPEG(pair, true); !good || len(j.images) != 2 {
		t.Errorf("two photos are misread: %+v, %v", j, good)
	}
	if wholeJPEG(pair[:len(pair)-1]) {
		t.Error("a cut second photo passes")
	}
	if _, good := intactJPEG(load(t, "shortfirst.mpo"), false); good {
		t.Error("an MPO file with a short first image passes")
	}
	for _, name := range []string{"iccpal.png", "bits.png"} {
		if p := readPNG(load(t, name)); !p.complete || !p.loses {
			t.Errorf("%s: %+v", name, p)
		}
	}
	missing := bytes.Replace(load(t, "pages.tif"), []byte{0x17, 1}, []byte{0x16, 1}, 1)
	if wholeTIFF(missing) {
		t.Error("a TIFF without the lengths of its strips passes")
	}
	for name, want := range map[string]bool{"thumb.mpo": true, "cutthumb.mpo": false} {
		data := load(t, name)
		if _, first := intactJPEG(data, false); !first || wholeJPEG(data) != want {
			t.Errorf("%s is misread", name)
		}
	}
	for name, want := range map[string]bool{"moving.png": true, "wide.png": false} {
		if p := readPNG(load(t, name)); !p.complete || p.animated != want || p.loses {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

func TestNoRoom(t *testing.T) {
	for name, flags := range map[string]map[string]string{
		"border": {"border": "5", "pagesize": "10x10"}, "imgsize": {"imgsize": "0.00001"}, "pagesize": {"pagesize": "0.00001"},
	} {
		raw := bytes.Replace(load(t, "plain.pdf.real"), []byte("40.0000 0 0 20.0000"), []byte("00.0000 0 0 20.0000"), 1)
		var usage *InvalidError
		if _, err := (Request{}).verify(raw, layout{flags: flags}); !errors.As(err, &usage) || usage.Hint != name {
			t.Errorf("%s gave %v", name, err)
		}
	}
}
