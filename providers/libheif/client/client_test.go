package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func section(data []byte) *io.SectionReader {
	return io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
}

func pngOf(r *io.SectionReader) (Picture, error) { return readPNG(r) }

// TestDamagedImages cuts each real file at every length, and adds a byte at its end.
func TestDamagedImages(t *testing.T) {
	for _, tc := range []struct {
		file string
		read func(*io.SectionReader) (Picture, error)
		want Picture
	}{
		{"image.png", pngOf, Picture{64, 48, 8, false}},
		{"alpha.png", pngOf, Picture{32, 32, 8, true}},
		{"image.jpg", readJPEG, Picture{64, 48, 8, false}},
		{"image.webp", readWebP, Picture{64, 48, 8, false}},
		{"alpha.webp", readWebP, Picture{32, 32, 8, true}},
		{"lossless.webp", readWebP, Picture{64, 48, 8, false}},
		{"image.y4m", readY4M, Picture{64, 48, 8, false}},
		{"image.tif", readTIFF, Picture{64, 48, 8, false}},
		{"deep.tif", readTIFF, Picture{64, 48, 10, false}},
	} {
		data, err := os.ReadFile("testdata/" + tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := tc.read(section(data)); err != nil || got != tc.want {
			t.Errorf("%s: %+v %v", tc.file, got, err)
		}
		for n := range data {
			if _, err := tc.read(section(data[:n])); err == nil {
				t.Errorf("%s: a cut at %d of %d passes", tc.file, n, len(data))
				break
			}
		}
		longer := append(bytes.Clone(data), 0)
		if _, err := tc.read(section(longer)); err == nil {
			t.Errorf("%s: a byte after the end passes", tc.file)
		}
	}
}

// TestShortWebP keeps the sizes of the file and of its chunk right, and makes the content too short or unlike the canvas.
func TestShortWebP(t *testing.T) {
	file := func(chunks string) string { return "RIFF" + string(rune(4+len(chunks))) + "\x00\x00\x00WEBP" + chunks }
	const canvas = "VP8X\x0a\x00\x00\x00\x00\x00\x00\x00\x3f\x00\x00\x2f\x00\x00"
	for name, tc := range map[string]struct {
		data string
		want bool
	}{
		"frame":              {file("VP8 \x0a\x00\x00\x00\x00\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), true},
		"cut head":           {file("VP8 \x09\x00\x00\x00\x00\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), false},
		"cut partition":      {file("VP8 \x0a\x00\x00\x00\x20\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), false},
		"part of a video":    {file("VP8 \x0a\x00\x00\x00\x01\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), false},
		"canvas":             {file(canvas + "VP8 \x0a\x00\x00\x00\x00\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), true},
		"other canvas":       {file(canvas + "VP8 \x0a\x00\x00\x00\x00\x00\x00\x9d\x01\x2a\x41\x00\x30\x00"), false},
		"cut lossless":       {file("VP8L\x04\x00\x00\x00\x2f\x3f\xc0\x0b"), false},
		"empty transparency": {file("ALPH\x00\x00\x00\x00VP8 \x0a\x00\x00\x00\x00\x00\x00\x9d\x01\x2a\x40\x00\x30\x00"), false},
	} {
		if _, err := readWebP(section([]byte(tc.data))); (err == nil) != tc.want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDamagedPixels(t *testing.T) {
	data, err := os.ReadFile("testdata/image.png")
	if err != nil {
		t.Fatal(err)
	}
	for n := range data {
		changed := bytes.Clone(data)
		changed[n] ^= 0xff
		if _, err := readPNG(section(changed)); err == nil {
			t.Errorf("a changed byte at %d passes", n)
		}
	}
}

func TestReadable(t *testing.T) {
	for _, tc := range []struct {
		kind, data string
		want       bool
	}{
		{"exif", "II*\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00", true},
		{"exif", "MM\x00*\x00\x00\x00\x08\x00\x00\x00\x00\x00\x00", true},
		{"exif", "MM\x00*\x00\x00\x00\x08\x00\x01\x00\x00\x00\x00", false},
		{"exif", "II*\x00\xff\x00\x00\x00\x00\x00\x00\x00\x00\x00", false},
		{"exif", "\x00\x00\x00\x00II*\x00\x08\x00\x00\x00\x00\x00", false},
		{"exif", "II*\x00", false},
		{"xmp", "<a><b/></a>\x00", true},
		{"xmp", "<a>", false},
		{"xmp", "text", false},
	} {
		if got := readable(tc.kind, section([]byte(tc.data))); got != tc.want {
			t.Errorf("%s %q: %v", tc.kind, tc.data, got)
		}
	}
}

func TestMapOutput(t *testing.T) {
	var conflict *ConflictError
	var occupied *OverwriteRequiredError
	if err := mapOutput("x", platform.ErrOutputChanged, false); !errors.As(err, &conflict) {
		t.Error(err)
	}
	if err := mapOutput("x", fs.ErrExist, true); !errors.As(err, &conflict) {
		t.Error(err)
	}
	if err := mapOutput("x", fs.ErrExist, false); !errors.As(err, &occupied) {
		t.Error(err)
	}
	if err := mapOutput("x", fs.ErrPermission, true); !errors.Is(err, fs.ErrPermission) {
		t.Error(err)
	}
}

// TestLogInPieces feeds the log byte by byte, with a line that is too long to keep.
func TestLogInPieces(t *testing.T) {
	r := logReader{dir: "/t"}
	for _, b := range []byte("decoding image... 9%\rWritten to /t/image.png\nWritten to /u/a.png\n" + string(bytes.Repeat([]byte("f"), 3*lineLimit)) + "\nDepth image written to /t/image-depth.png\n") {
		_, _ = r.Write([]byte{b})
	}
	if len(r.images) != 1 || r.images[0] != "image.png" || len(r.auxiliary) != 1 || r.auxiliary[0] != "image-depth.png" || len(r.line) != 0 {
		t.Errorf("%+v", r)
	}
}
