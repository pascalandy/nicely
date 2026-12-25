package client

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math"
)

var errImage = errors.New("malformed image")

// checkImage decodes the whole image. It returns the mean brightness from 0 to 255, and whether one color fills the image.
func checkImage(raw []byte, format string, width, height int) (float64, bool, error) {
	var img image.Image
	var err error
	if format == "png" {
		r := bytes.NewReader(raw)
		if img, err = png.Decode(r); err == nil && r.Len() > 0 {
			err = errImage
		}
	} else if img, err = jpeg.Decode(bytes.NewReader(raw)); err == nil && bytes.Index(raw, []byte{0xFF, 0xD9}) != len(raw)-2 {
		// The end marker cannot occur inside the data, so other data follows it.
		err = errImage
	}
	if err != nil {
		return 0, false, err
	}
	if img.Bounds() != image.Rect(0, 0, width, height) {
		return 0, false, errors.New("the image has another size")
	}
	var sum, low, high int
	low = math.MaxInt
	add := func(n int) { sum, low, high = sum+n, min(low, n), max(high, n) }
	switch m := img.(type) {
	case *image.RGBA:
		for i := 0; i < len(m.Pix); i += 4 {
			add(299*int(m.Pix[i]) + 587*int(m.Pix[i+1]) + 114*int(m.Pix[i+2]))
		}
	case *image.YCbCr:
		for y := range height {
			for _, n := range m.Y[y*m.YStride:][:width] {
				add(1000 * int(n))
			}
		}
	default:
		return 0, false, errors.New("the image has another color model")
	}
	return float64(sum) / 1000 / float64(width*height), low == high, nil
}
