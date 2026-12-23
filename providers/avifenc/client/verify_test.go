package client

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func box(kind string, payload []byte) []byte {
	b := make([]byte, 8, 8+len(payload))
	binary.BigEndian.PutUint32(b[:4], uint32(8+len(payload)))
	copy(b[4:8], kind)
	return append(b, payload...)
}

func ftyp(major string, compat ...string) []byte {
	p := []byte(major + "\x00\x00\x00\x00")
	for _, c := range compat {
		p = append(p, c...)
	}
	return box("ftyp", p)
}

func stillAVIF() []byte {
	return bytes.Join([][]byte{ftyp("avif", "avif", "mif1"), box("meta", make([]byte, minMetaBody)), box("mdat", []byte("payload"))}, nil)
}

func TestVerifyAVIFAcceptsCompleteFiles(t *testing.T) {
	cases := map[string][]byte{
		"still":    stillAVIF(),
		"sequence": bytes.Join([][]byte{ftyp("avis", "avis", "msf1"), box("moov", make([]byte, minMoovBody)), box("mdat", []byte("frames"))}, nil),
	}
	for name, data := range cases {
		if err := VerifyAVIF(bytes.NewReader(data)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestVerifyAVIFRefusesIncompleteAndForeignFiles(t *testing.T) {
	still := stillAVIF()
	cases := map[string][]byte{
		"empty":            {},
		"ftyp empty meta":  bytes.Join([][]byte{ftyp("avif"), box("meta", nil)}, nil),
		"missing mdat":     bytes.Join([][]byte{ftyp("avif", "avif"), box("meta", make([]byte, minMetaBody))}, nil),
		"empty mdat":       bytes.Join([][]byte{ftyp("avif", "avif"), box("meta", make([]byte, minMetaBody)), box("mdat", nil)}, nil),
		"short meta":       bytes.Join([][]byte{ftyp("avif", "avif"), box("meta", make([]byte, 4)), box("mdat", []byte("payload"))}, nil),
		"truncated mdat":   still[:len(still)-3],
		"truncated header": still[:len(still)-len(box("mdat", []byte("payload")))+3],
		"no meta or moov":  bytes.Join([][]byte{ftyp("avif", "avif"), box("mdat", []byte("payload"))}, nil),
		"wrong brand":      bytes.Join([][]byte{ftyp("mp42", "isom"), box("meta", make([]byte, minMetaBody)), box("mdat", []byte("payload"))}, nil),
		"not first":        bytes.Join([][]byte{box("meta", make([]byte, minMetaBody)), ftyp("avif", "avif"), box("mdat", []byte("payload"))}, nil),
		"trailing bytes":   append(append([]byte{}, still...), 0x00, 0x01, 0x02),
		"zero-length box":  append(append([]byte{}, ftyp("avif", "avif")...), 0, 0, 0, 0, 'm', 'e', 't', 'a'),
		"plain text":       []byte("not an image at all"),
	}
	for name, data := range cases {
		if err := VerifyAVIF(bytes.NewReader(data)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

func TestVerifyAVIFAcceptsLargeSize(t *testing.T) {
	payload := []byte("payload")
	b := make([]byte, 16)
	binary.BigEndian.PutUint32(b[:4], 1)
	copy(b[4:8], "mdat")
	binary.BigEndian.PutUint64(b[8:16], uint64(16+len(payload)))
	data := bytes.Join([][]byte{ftyp("avif", "avif"), box("meta", make([]byte, minMetaBody)), append(b, payload...)}, nil)
	if err := VerifyAVIF(bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

func TestIsAVIFBrandSkipsMinorVersion(t *testing.T) {
	if isAVIFBrand([]byte("mp42" + "avif" + "isom")) {
		t.Fatal("minor version read as a brand")
	}
}

func TestParseAVIFInfo(t *testing.T) {
	valid := `Image decoded: sample.avif
 * Resolution     : 128x64
 * Bit Depth      : 10
 * Progressive    : Active
 * Progressive Image Frames: (2 expected frames)
   * Decoded frame [0] [pts 0.00 (0 timescales)] [duration 1.00 (1 timescales)] [128x64]
   * Decoded frame [1] [pts 0.00 (0 timescales)] [duration 1.00 (1 timescales)] [128x64]
`
	info, err := parseAVIFInfo([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 128 || info.Height != 64 || info.BitDepth != 10 || info.Frames != 2 || !info.Progressive {
		t.Fatalf("unexpected info: %+v", info)
	}

	badCases := map[string]string{
		"no decoded frames": " * Resolution : 64x64\n * Bit Depth : 8\n",
		"wrong frame size":  " * Resolution : 64x64\n * Bit Depth : 8\n * Decoded frame [0] [32x32]\n",
		"skipped frame idx": " * Resolution : 64x64\n * Bit Depth : 8\n * Decoded frame [1] [64x64]\n",
		"invalid bit depth": " * Resolution : 64x64\n * Bit Depth : 9\n * Decoded frame [0] [64x64]\n",
	}
	for name, out := range badCases {
		if _, err := parseAVIFInfo([]byte(out)); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}

func TestReadInputDimensionsAndPixelsEqual(t *testing.T) {
	dir := t.TempDir()
	imgA := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	imgB := image.NewNRGBA(image.Rect(0, 0, 8, 6))
	imgA.SetNRGBA(2, 3, color.NRGBA{R: 10, G: 20, B: 30, A: 200})
	imgB.SetNRGBA(2, 3, color.NRGBA{R: 10, G: 20, B: 30, A: 200})
	imgA.SetNRGBA(0, 0, color.NRGBA{R: 123, G: 45, B: 67, A: 0})
	imgB.SetNRGBA(0, 0, color.NRGBA{R: 123, G: 45, B: 67, A: 0})
	if !pixelsEqual(imgA, imgB) {
		t.Fatal("identical images reported unequal")
	}
	imgB.SetNRGBA(0, 0, color.NRGBA{R: 124, G: 45, B: 67, A: 0})
	if pixelsEqual(imgA, imgB) {
		t.Fatal("altered transparent pixel reported equal")
	}
	imgB.SetNRGBA(0, 0, color.NRGBA{R: 123, G: 45, B: 67, A: 0})
	imgB.SetNRGBA(2, 3, color.NRGBA{R: 11, G: 20, B: 30, A: 200})
	if pixelsEqual(imgA, imgB) {
		t.Fatal("altered image reported equal")
	}
	pngPath := filepath.Join(dir, "sample.png")
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, imgA); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if w, h, ok := readInputDimensions(pngPath); !ok || w != 8 || h != 6 {
		t.Fatalf("got %dx%d (%v)", w, h, ok)
	}
	y4mPath := filepath.Join(dir, "clip.y4m")
	if err := os.WriteFile(y4mPath, []byte("YUV4MPEG2 W32 H24 F30:1 Ip A1:1 C420\nFRAME\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if w, h, ok := readInputDimensions(y4mPath); !ok || w != 32 || h != 24 {
		t.Fatalf("got %dx%d (%v)", w, h, ok)
	}
}

func TestSiblingAVIFDecDirFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	realDir := filepath.Join(dir, "real")
	linkDir := filepath.Join(dir, "link")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(linkDir, 0o700); err != nil {
		t.Fatal(err)
	}
	enc := filepath.Join(realDir, "avifenc")
	dec := filepath.Join(realDir, "avifdec")
	for _, p := range []string{enc, dec} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(linkDir, "avifenc")
	if err := os.Symlink(enc, link); err != nil {
		t.Fatal(err)
	}
	if got := siblingAVIFDecDir(link); got != realDir {
		t.Fatalf("got %q, want %q", got, realDir)
	}
}
