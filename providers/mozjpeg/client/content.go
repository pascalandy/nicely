package client

import (
	"errors"
	"image"
	"image/color"
	"strconv"
)

var errWrongContent = errors.New("unexpected JPEG content")

func (r Request) verify(src image.Image, bounds image.Rectangle, dst image.Image) error {
	w, h := bounds.Dx(), bounds.Dy()
	expected := bounds
	var area image.Rectangle
	switch r.Verb {
	case "transpose":
		expected = image.Rect(0, 0, h, w)
	case "rotate":
		if r.Value != "180" {
			expected = image.Rect(0, 0, h, w)
		}
	case "crop", "wipe":
		m := region.FindStringSubmatch(r.Value)
		var v [4]int
		for i, s := range m[1:] {
			v[i], _ = strconv.Atoi(s)
		}
		area = image.Rect(0, 0, v[0], v[1]).Add(image.Pt(v[2], v[3]))
		if r.Verb == "crop" {
			expected = area.Sub(area.Min)
		}
	case "grayscale":
		if _, ok := dst.(*image.Gray); !ok {
			return errWrongContent
		}
	}
	if dst.Bounds() != expected {
		return errWrongContent
	}
	if r.Verb == "encode" {
		return nil
	}
	for y := 0; y < expected.Dy(); y++ {
		for x := 0; x < expected.Dx(); x++ {
			a, b := x, y
			switch r.Verb {
			case "transpose":
				a, b = y, x
			case "rotate":
				switch r.Value {
				case "90":
					a, b = y, h-1-x
				case "180":
					a, b = w-1-x, h-1-y
				case "270":
					a, b = w-1-y, x
				}
			case "flip":
				if r.Value == "horizontal" {
					a = w - 1 - x
				} else {
					b = h - 1 - y
				}
			case "crop":
				a, b = x+area.Min.X, y+area.Min.Y
			}
			got := dst.At(x, y)
			if r.Verb == "wipe" && image.Pt(x, y).In(area) {
				red, g, blue, _ := got.RGBA()
				if red != 0x8080 || red != g || g != blue {
					return errWrongContent
				}
				continue
			}
			want := src.At(a, b)
			if r.Verb == "grayscale" {
				if c, ok := want.(color.YCbCr); ok {
					want = color.Gray{Y: c.Y}
				}
			}
			if want != got {
				// Reflecting or transposing DCT blocks can change rounding in the two IDCT passes.
				if r.Verb == "transpose" || r.Verb == "rotate" || r.Verb == "flip" {
					if closeSample(want, got) {
						continue
					}
				}
				return errWrongContent
			}
		}
	}
	return nil
}

func closeSample(a, b color.Color) bool {
	x, y := color.YCbCrModel.Convert(a).(color.YCbCr), color.YCbCrModel.Convert(b).(color.YCbCr)
	near := func(a, b uint8) bool { return int(a)-int(b) <= 1 && int(b)-int(a) <= 1 }
	return near(x.Y, y.Y) && near(x.Cb, y.Cb) && near(x.Cr, y.Cr)
}
