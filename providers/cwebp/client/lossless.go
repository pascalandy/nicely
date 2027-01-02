package client

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var pngSignature = []byte("\x89PNG\r\n\x1a\n")

func shouldVerifyLossless(f map[string]string) bool {
	if f["lossless"] != "true" {
		return false
	}
	return f["crop"] == "" && f["resize"] == "" && f["no-alpha"] != "true" && f["blend"] == "" && f["yuv"] == ""
}

func (c Client) verifyLosslessPNG(ctx context.Context, call provider.Call, srcImg image.Image, stagePath string) error {
	tmpDir, err := os.MkdirTemp("", "cwebp-verify-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	decPNG := filepath.Join(tmpDir, "decoded.png")
	decoder := c.program("dwebp", stagePath, platform.FileArg(stagePath), "-o", platform.FileArg(decPNG))
	ended, problem := wrap.Exec(ctx, call, decoder)
	if problem != nil {
		return &WrapError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return errMalformed
	}
	dstImg, ok, err := read8BitPNG(decPNG)
	if err != nil || !ok {
		return errMalformed
	}
	return compareLosslessPixels(ctx, srcImg, dstImg)
}

func read8BitPNG(path string) (image.Image, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	if !bytes.HasPrefix(raw, pngSignature) {
		return nil, false, nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false, err
	}
	switch img.(type) {
	case *image.RGBA64, *image.NRGBA64, *image.Gray16:
		return nil, false, nil
	}
	return img, true, nil
}

func compareLosslessPixels(ctx context.Context, a, b image.Image) error {
	mismatch := errors.New("lossless output pixels do not match input PNG")
	ba, bb := a.Bounds(), b.Bounds()
	if ba.Dx() != bb.Dx() || ba.Dy() != bb.Dy() {
		return mismatch
	}
	for y := 0; y < ba.Dy(); y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := 0; x < ba.Dx(); x++ {
			ca := color.NRGBAModel.Convert(a.At(ba.Min.X+x, ba.Min.Y+y)).(color.NRGBA)
			cb := color.NRGBAModel.Convert(b.At(bb.Min.X+x, bb.Min.Y+y)).(color.NRGBA)
			if ca.A != cb.A {
				return mismatch
			}
			if ca.A > 0 && (ca.R != cb.R || ca.G != cb.G || ca.B != cb.B) {
				return mismatch
			}
		}
	}
	return ctx.Err()
}
