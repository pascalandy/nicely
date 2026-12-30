package client

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openTempData(t *testing.T, name string, data []byte) *os.File {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestIntactPNMValid(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"p5-8bit", []byte("P5\n2 2\n255\n1234")},
		{"p5-comment-16bit", []byte("P5\n# grayscale sample\n2 2\n# 16-bit samples\n65535\n" + strings.Repeat("a", 8))},
		{"p5-crlf", []byte("P5\r\n2 2\r\n255\r\n1234")},
		{"p6-8bit", []byte("P6\n2 2\n255\nabcdefghijkl")},
		{"p6-16bit", []byte("P6\n2 2\n65535\n" + strings.Repeat("x", 24))},
		{"p7-grayscale", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nTUPLTYPE GRAYSCALE\nENDHDR\n1234")},
		{"p7-grayscale-alpha", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 2\nMAXVAL 255\nTUPLTYPE GRAYSCALE_ALPHA\nENDHDR\n12345678")},
		{"p7-rgb", []byte("P7\n# comment\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl")},
		{"p7-rgb-alpha", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n" + strings.Repeat("z", 16))},
		{"p7-16bit-no-tupltype", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 65535\nENDHDR\n" + strings.Repeat("z", 24))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !intact(openTempData(t, tc.name, tc.data)) {
				t.Fatalf("valid PNM rejected: %s", tc.name)
			}
		})
	}
}

func TestIntactPNMInvalid(t *testing.T) {
	ppm := "P6\n2 2\n255\nabcdefghijkl"
	pgm := "P5\n2 2\n255\n1234"
	pam := "P7\nWIDTH 2\nHEIGHT 2\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\nabcdefghijkl"
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"p6-concatenated", []byte(ppm + ppm)},
		{"p6-1x1-with-12-bytes", []byte("P6\n1 1\n255\nabcdefghijkl")},
		{"p6-truncated", []byte("P6\n2 2\n255\nabcdefghijk")},
		{"p6-extra-byte", []byte(ppm + "!")},
		{"p5-concatenated", []byte(pgm + pgm)},
		{"p5-extra-byte", []byte(pgm + "!")},
		{"p5-truncated-16bit", []byte("P5\n2 2\n65535\n1234567")},
		{"p5-zero-dim", []byte("P5\n0 2\n255\n")},
		{"p5-dim-too-large", []byte("P5\n16384 1\n255\n")},
		{"p5-maxval-zero", []byte("P5\n2 2\n0\n1234")},
		{"p5-maxval-too-large", []byte("P5\n2 2\n65536\n12345678")},
		{"p5-signed-width", []byte("P5\n+2 2\n255\n1234")},
		{"p5-magic-only", []byte("P5")},
		{"p5-bad-magic-line", []byte("P5 2 2 255\n1234")},
		{"p7-concatenated", []byte(pam + pam)},
		{"p7-extra-byte", []byte(pam + "!")},
		{"p7-truncated", []byte(pam[:len(pam)-1])},
		{"p7-depth-mismatch", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nTUPLTYPE RGB\nENDHDR\n1234")},
		{"p7-duplicate-width", []byte("P7\nWIDTH 2\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nENDHDR\n1234")},
		{"p7-missing-maxval", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nENDHDR\n1234")},
		{"p7-unknown-tupltype", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nTUPLTYPE BLACKANDWHITE\nENDHDR\n1234")},
		{"p7-crlf-endhdr", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\nENDHDR\r\n1234")},
		{"p7-missing-endhdr", []byte("P7\nWIDTH 2\nHEIGHT 2\nDEPTH 1\nMAXVAL 255\n1234")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if intact(openTempData(t, tc.name, tc.data)) {
				t.Fatalf("invalid PNM accepted: %s", tc.name)
			}
		})
	}
}

func TestIntactPNGTrailingBytes(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 2, 1))
	img.SetGray(0, 0, color.Gray{Y: 7})
	img.SetGray(1, 0, color.Gray{Y: 9})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if !intact(openTempData(t, "valid.png", raw)) {
		t.Fatal("valid PNG rejected")
	}
	if intact(openTempData(t, "trailing.png", append(append([]byte(nil), raw...), "extra"...))) {
		t.Fatal("PNG with trailing bytes accepted")
	}
	if intact(openTempData(t, "concat.png", append(append([]byte(nil), raw...), raw...))) {
		t.Fatal("concatenated PNG accepted")
	}
}
