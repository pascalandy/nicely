package client

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestReplies(t *testing.T) {
	for verb, text := range map[string]string{
		"objects": "box,1,2,3", "bounds": "0,1,NaN,2", "fonts": "serif: Example", "profile": "Reading: 0.01ms", "render": "unexpected",
	} {
		var r Result
		if r.parse(verb, text) == nil {
			t.Error(verb, "accepted", text)
		}
	}
	var r Result
	if err := r.parse("objects", "a,b,-1,2,3.25,4\n"); err != nil || len(r.Boxes) != 1 || r.Boxes[0] != (Box{"a,b", -1, 2, 3.25, 4}) {
		t.Fatal(r, err)
	}
}

func TestPNG(t *testing.T) {
	var b bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	img.Set(0, 1, color.White)
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := r.decode(bytes.NewReader(b.Bytes()), nil); err != nil || r.Visible != 1 || r.Width != 2 || r.Height != 3 {
		t.Fatal(r, err)
	}
	for _, raw := range [][]byte{b.Bytes()[:b.Len()-1], append(b.Bytes(), 1)} {
		if err := r.decode(bytes.NewReader(raw), nil); err == nil {
			t.Fatal("accepted damaged PNG")
		}
	}
	if err := r.decode(bytes.NewReader(b.Bytes()), map[string]string{"width": "7"}); err == nil {
		t.Fatal("ignored requested width")
	}
}
