package client

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestImageIntegrity(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for _, mime := range []string{"image/png", "image/jpeg"} {
		var buf bytes.Buffer
		if mime == "image/png" {
			if err := png.Encode(&buf, img); err != nil {
				t.Fatal(err)
			}
		} else if err := jpeg.Encode(&buf, img, nil); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "photo")
		check := func(want bool) {
			t.Helper()
			if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if readable(path, mime) != want {
				t.Fatalf("%s: want readable=%t", mime, want)
			}
		}
		check(true)
		if mime == "image/png" {
			buf.Bytes()[buf.Len()-1] ^= 1
		} else {
			buf.WriteString("garbage")
		}
		check(false)
	}
}
