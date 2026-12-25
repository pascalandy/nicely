package client

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"slices"
)

// checkOutput compares the staged file with the input and the request.
// It reports whether decoded pixels proved a lossless result.
func (r Request) checkOutput(raw []byte, src photo, staged []byte) (photo, bool, error) {
	out, err := parse(staged)
	if err != nil {
		return out, false, err
	}
	if out.width != src.width || out.height != src.height || out.components != src.components {
		return out, false, errors.New("the output dimensions or components differ from the input")
	}
	if r.Mode == Convert && out.progressive != r.Progressive {
		return out, false, errors.New("the output does not have the requested layout")
	}
	if err := r.checkMetadata(src, out); err != nil {
		return out, false, err
	}
	// Go cannot decode some valid files, such as arithmetic coding.
	before, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return out, false, nil
	}
	after, err := jpeg.Decode(bytes.NewReader(staged))
	if err != nil {
		return out, false, err
	}
	if r.Mode == Compress {
		return out, false, nil
	}
	if !samePixels(before, after) {
		return out, false, errors.New("the output pixels differ from the input")
	}
	return out, true, nil
}

func (r Request) checkMetadata(src, out photo) error {
	keep := func(kind Kind) bool { return r.Mode != Strip || slices.Contains(r.Keep, kind) }
	if !slices.EqualFunc(tracked(src, keep), tracked(out, func(Kind) bool { return true }), sameSegment) {
		return errors.New("the output metadata differs from the request")
	}
	want := src.trailing
	if r.Mode == Strip {
		want = nil
	}
	if !bytes.Equal(want, out.trailing) {
		return errors.New("the data after the image differs from the request")
	}
	return nil
}

func tracked(p photo, keep func(Kind) bool) []segment {
	var kept []segment
	for _, s := range p.segments {
		if s.kind != encoder && keep(s.kind) {
			kept = append(kept, s)
		}
	}
	return kept
}

func sameSegment(a, b segment) bool {
	if a.marker != b.marker || a.kind != b.kind || len(a.content) != len(b.content) {
		return false
	}
	return a.kind == multiPicture || bytes.Equal(a.content, b.content)
}

// samePixels compares visible samples. Encoders may fill the padding differently.
func samePixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	w, h := a.Bounds().Dx(), a.Bounds().Dy()
	switch x := a.(type) {
	case *image.YCbCr:
		y, ok := b.(*image.YCbCr)
		if !ok || x.SubsampleRatio != y.SubsampleRatio {
			return false
		}
		last := x.COffset(w-1, h-1)
		cw, ch := last%x.CStride+1, last/x.CStride+1
		return sameRows(x.Y, y.Y, x.YStride, y.YStride, w, h) &&
			sameRows(x.Cb, y.Cb, x.CStride, y.CStride, cw, ch) &&
			sameRows(x.Cr, y.Cr, x.CStride, y.CStride, cw, ch)
	case *image.Gray:
		y, ok := b.(*image.Gray)
		return ok && sameRows(x.Pix, y.Pix, x.Stride, y.Stride, w, h)
	case *image.CMYK:
		y, ok := b.(*image.CMYK)
		return ok && sameRows(x.Pix, y.Pix, x.Stride, y.Stride, 4*w, h)
	case *image.RGBA:
		y, ok := b.(*image.RGBA)
		return ok && sameRows(x.Pix, y.Pix, x.Stride, y.Stride, 4*w, h)
	}
	return false
}

func sameRows(a, b []byte, strideA, strideB, width, height int) bool {
	for row := range height {
		if !bytes.Equal(a[row*strideA:row*strideA+width], b[row*strideB:row*strideB+width]) {
			return false
		}
	}
	return true
}
