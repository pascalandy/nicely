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
			n := buf.Len()
			buf.WriteString("garbage")
			check(false)
			buf.Truncate(n)
			buf.Bytes()[n-1] ^= 1
		} else {
			buf.WriteString("garbage")
		}
		check(false)
	}
}

func TestJPEGEnd(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	original := buf.Bytes()
	// The comment contains the same byte pair as an end marker.
	comment := []byte{0xff, 0xfe, 0, 4, 0xff, 0xd9}
	withComment := bytes.Join([][]byte{original[:2], comment, original[2:]}, nil)
	for _, tc := range []struct {
		name string
		data []byte
		want bool
	}{
		{"comment", withComment, true},
		{"second-end", append(bytes.Clone(original), 'x', 0xff, 0xd9), false},
		{"second-image", append(bytes.Clone(original), original...), false},
		{"comment-and-trailer", append(bytes.Clone(withComment), 0xff, 0xd9), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.jpg")
			if err := os.WriteFile(path, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if got := readable(path, "image/jpeg"); got != tc.want {
				t.Fatalf("readable = %v, want %v", got, tc.want)
			}
		})
	}
}
