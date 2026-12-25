package client

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func parsed(t *testing.T, raw []byte) photo {
	t.Helper()
	p, err := parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseReadsStructure(t *testing.T) {
	photo := parsed(t, fixture(t, "photo.jpg"))
	if photo.width != 96 || photo.height != 64 || photo.components != 3 || photo.progressive || len(photo.trailing) != 0 {
		t.Fatalf("got %+v", photo)
	}
	if !parsed(t, fixture(t, "progressive.jpg")).progressive {
		t.Fatal("progressive layout not found")
	}
	tagged := parsed(t, fixture(t, "tagged.jpg"))
	for _, kind := range []Kind{Comment, Exif, ICC, IPTC, XMP} {
		if !tagged.has(kind) || photo.has(kind) {
			t.Fatalf("%s: wrong presence", kind)
		}
	}
	if !tagged.rotated() || photo.rotated() {
		t.Fatal("wrong rotation")
	}
	hdr := parsed(t, fixture(t, "hdr.jpg"))
	if !hdr.has(multiPicture) || !bytes.Equal(hdr.trailing, fixture(t, "optimal.jpg")) {
		t.Fatal("the second image was not found")
	}
}

func TestParseRefusesDamage(t *testing.T) {
	whole := fixture(t, "photo.jpg")
	for name, raw := range map[string][]byte{
		"empty": nil, "text": []byte("not a jpeg"), "start only": whole[:2], "in a segment": whole[:30],
		"before the scan": whole[:300], "in the scan": fixture(t, "truncated.jpg"), "no end marker": whole[:len(whole)-2],
	} {
		if _, err := parse(raw); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestOrientationIsBounded(t *testing.T) {
	entry := []byte("II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x03\x00\x00\x00")
	if got := orientation(entry); got != 3 {
		t.Fatalf("little endian: got %d", got)
	}
	for n := range entry {
		if got := orientation(entry[:n]); got != 0 {
			t.Fatalf("cut at %d: got %d", n, got)
		}
	}
	if got := orientation([]byte("II*\x00\xff\xff\xff\xff\x01\x00")); got != 0 {
		t.Fatalf("offset outside the data: got %d", got)
	}
}

func TestDropSecondEnd(t *testing.T) {
	image, end, extra := fixture(t, "gray.jpg"), []byte{0xFF, 0xD9}, []byte("extra")
	path := filepath.Join(t.TempDir(), "stage.jpg")
	for _, tc := range []struct{ in, trailing, want []byte }{
		{slices.Concat(image, end), nil, image},
		{slices.Concat(image, end, extra), extra, slices.Concat(image, extra)},
		{image, nil, image},
		{slices.Concat(image, extra), extra, slices.Concat(image, extra)},
		{slices.Concat(image, end, end), nil, slices.Concat(image, end, end)},
	} {
		if err := os.WriteFile(path, tc.in, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := dropSecondEnd(path, tc.trailing); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); !bytes.Equal(got, tc.want) {
			t.Fatalf("got %d bytes, want %d", len(got), len(tc.want))
		}
	}
}

// TestSizeLimit accepts an input of exactly the limit, and refuses one byte more.
func TestSizeLimit(t *testing.T) {
	path := filepath.Join("..", "testdata", "photo.jpg")
	size := int64(len(fixture(t, "photo.jpg")))
	if _, err := load(path, size); err != nil {
		t.Fatal(err)
	}
	var large *TooLargeError
	if _, err := load(path, size-1); !errors.As(err, &large) {
		t.Fatalf("got %v", err)
	}
	if MaxBytes != 256_000_000 {
		t.Fatal("the hint says 256 MB")
	}
}
