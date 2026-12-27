package client

import (
	"image"
	"image/color"
	"testing"
)

func TestRejectWrongResult(t *testing.T) {
	src := image.NewYCbCr(image.Rect(0, 0, 32, 32), image.YCbCrSubsampleRatio444)
	for i := range src.Y {
		src.Y[i] = uint8(i % 251)
	}
	for _, r := range []Request{{Verb: "rotate", Value: "90"}, {Verb: "rotate", Value: "180"}, {Verb: "rotate", Value: "270"}, {Verb: "flip", Value: "horizontal"}, {Verb: "flip", Value: "vertical"}, {Verb: "transpose"}, {Verb: "crop", Value: "16x16+0+0"}, {Verb: "grayscale"}, {Verb: "wipe", Value: "16x16+0+0"}} {
		if r.verify(src, src.Bounds(), src) == nil {
			t.Fatalf("accepted copy for %v", r)
		}
	}
	gray := image.NewGray(src.Bounds())
	gray.SetGray(0, 0, color.Gray{Y: 42})
	if (Request{Verb: "optimize"}).verify(src, src.Bounds(), gray) == nil {
		t.Fatal("accepted changed pixels")
	}
}
