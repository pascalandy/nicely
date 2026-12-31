package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxImageFileBytes = 64 << 20
	maxImagePixels    = 100_000_000
	defaultJPEGQual   = 85
)

var supportedImageExts = map[string]bool{
	"jpg": true, "jpeg": true, "png": true, "webp": true, "gif": true,
	"bmp": true, "tif": true, "tiff": true, "heic": true, "heif": true,
	"avif": true, "psd": true, "raw": true, "dng": true, "cr2": true,
	"cr3": true, "nef": true, "arw": true, "orf": true, "rw2": true,
	"svg": true, "ico": true, "jxl": true,
}

// IsSupportedImageExt reports whether an Eagle item extension is an image format.
func IsSupportedImageExt(ext string) bool {
	return supportedImageExts[strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))]
}

// ImageError reports a local image resolution or decoding error for one item.
type ImageError struct {
	ItemID string
	Detail string
}

func (e *ImageError) Error() string { return fmt.Sprintf("image %s: %s", e.ItemID, e.Detail) }

// LoadImageDataURL reads an Eagle item's local image and returns a base64 data URL.
func LoadImageDataURL(
	ctx context.Context,
	libraryPath string,
	item EagleItem,
	sourceMode string,
	maxDim int,
	fallbackThumb func(context.Context, string) (string, error),
) (string, error) {
	origPath, thumbPath := locateItemFiles(libraryPath, item)
	needThumb := thumbPath == "" && fallbackThumb != nil &&
		(sourceMode == "thumbnail" || (sourceMode == "auto" && (origPath == "" || !isStdlibDecodedExt(item.Ext))))
	var thumbServiceErr error
	if needThumb {
		resolved, err := fallbackThumb(ctx, item.ID)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if isTransportOrTransientEagleErr(err) {
				thumbServiceErr = err
			}
		} else if resolved != "" {
			thumbPath = resolved
		}
	}

	var candidates []string
	switch sourceMode {
	case "original":
		if origPath != "" {
			candidates = append(candidates, origPath)
		}
	case "thumbnail":
		if thumbPath != "" {
			candidates = append(candidates, thumbPath)
		}
		if origPath != "" && (item.NoThumbnail || len(candidates) == 0) {
			candidates = append(candidates, origPath)
		}
	default:
		if origPath != "" && isStdlibDecodedExt(item.Ext) {
			candidates = append(candidates, origPath)
			if thumbPath != "" && thumbPath != origPath {
				candidates = append(candidates, thumbPath)
			}
		} else {
			if thumbPath != "" {
				candidates = append(candidates, thumbPath)
			}
			if origPath != "" && origPath != thumbPath {
				candidates = append(candidates, origPath)
			}
		}
	}

	if len(candidates) == 0 {
		if thumbServiceErr != nil {
			return "", thumbServiceErr
		}
		return "", &ImageError{ItemID: item.ID, Detail: "no readable local image or thumbnail found"}
	}
	var lastErr error
	for _, path := range candidates {
		dataURL, err := encodeImageFile(path, maxDim)
		if err == nil {
			return dataURL, nil
		}
		lastErr = err
	}
	if thumbServiceErr != nil {
		return "", thumbServiceErr
	}
	return "", &ImageError{ItemID: item.ID, Detail: lastErr.Error()}
}

func isStdlibDecodedExt(ext string) bool {
	switch strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), ".")) {
	case "jpg", "jpeg", "png", "gif":
		return true
	default:
		return false
	}
}

func locateItemFiles(libraryPath string, item EagleItem) (origPath, thumbPath string) {
	if strings.TrimSpace(libraryPath) == "" || strings.TrimSpace(item.ID) == "" {
		return "", ""
	}
	infoDir := filepath.Join(libraryPath, "images", item.ID+".info")
	entries, err := os.ReadDir(infoDir)
	if err != nil {
		return "", ""
	}
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(item.Ext), "."))
	wantOrig := strings.ToLower(item.Name + "." + ext)
	wantThumb := strings.ToLower(item.Name + "_thumbnail.png")

	var fallbackOrig, fallbackThumb string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if lower == "metadata.json" || strings.HasPrefix(lower, ".") {
			continue
		}
		full := filepath.Join(infoDir, name)
		if lower == wantThumb {
			thumbPath = full
			continue
		}
		if strings.Contains(lower, "_thumbnail.") {
			if fallbackThumb == "" {
				fallbackThumb = full
			}
			continue
		}
		if ext != "" && lower == wantOrig {
			origPath = full
			continue
		}
		if ext != "" && strings.HasSuffix(lower, "."+ext) && fallbackOrig == "" {
			fallbackOrig = full
		}
	}
	if origPath == "" {
		origPath = fallbackOrig
	}
	if thumbPath == "" {
		thumbPath = fallbackThumb
	}
	return origPath, thumbPath
}

func encodeImageFile(path string, maxDim int) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("image path is not a regular file")
	}
	if info.Size() == 0 {
		return "", errors.New("image file is empty")
	}
	if info.Size() > maxImageFileBytes {
		return "", fmt.Errorf("image file exceeds %d bytes", maxImageFileBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxImageFileBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || int64(len(raw)) > maxImageFileBytes {
		return "", errors.New("invalid image file size")
	}
	if isValidWebP(raw) {
		return "data:image/webp;base64," + base64.StdEncoding.EncodeToString(raw), nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("unsupported or damaged image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return "", errors.New("image dimensions out of safe bounds")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("damaged image data: %w", err)
	}
	orient := 1
	if format == "jpeg" {
		orient = jpegOrientation(raw)
		if orient > 1 {
			img = applyOrientation(img, orient)
		}
	}
	b := img.Bounds()
	if maxDim > 0 && (b.Dx() > maxDim || b.Dy() > maxDim) {
		resized := downscaleImage(img, maxDim)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: defaultJPEGQual}); err != nil {
			return "", err
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}
	if !isImageOpaque(img) {
		flat := flattenOnWhite(img)
		var buf bytes.Buffer
		if err := png.Encode(&buf, flat); err != nil {
			return "", err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}
	if format == "jpeg" && orient > 1 {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: defaultJPEGQual}); err != nil {
			return "", err
		}
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}
	switch format {
	case "jpeg":
		return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw), nil
	case "png":
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw), nil
	default:
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return "", err
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
	}
}

func isTransportOrTransientEagleErr(err error) bool {
	var unreach *UnreachableError
	if errors.As(err, &unreach) {
		return true
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Transient
}

func isImageOpaque(img image.Image) bool {
	if op, ok := img.(interface{ Opaque() bool }); ok {
		return op.Opaque()
	}
	return false
}

func flattenOnWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := src.At(x, y).RGBA()
			invA := 0xFFFF - a
			dst.SetRGBA(x-b.Min.X, y-b.Min.Y, color.RGBA{
				R: uint8((r + invA) >> 8),
				G: uint8((g + invA) >> 8),
				B: uint8((bl + invA) >> 8),
				A: 255,
			})
		}
	}
	return dst
}

func isValidWebP(raw []byte) bool {
	if len(raw) < 20 || string(raw[:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
		return false
	}
	riffSize := int(binary.LittleEndian.Uint32(raw[4:8]))
	if riffSize < 12 || riffSize+8 != len(raw) {
		return false
	}
	chunk := string(raw[12:16])
	return chunk == "VP8 " || chunk == "VP8L" || chunk == "VP8X"
}

// downscaleImage scales img to fit within maxDim, compositing alpha over white.
func downscaleImage(src image.Image, maxDim int) *image.RGBA {
	b := src.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	var dstW, dstH int
	if srcW >= srcH {
		dstW = maxDim
		dstH = max(1, (srcH*maxDim+srcW/2)/srcW)
	} else {
		dstH = maxDim
		dstW = max(1, (srcW*maxDim+srcH/2)/srcH)
	}
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := range dstH {
		y0 := b.Min.Y + y*srcH/dstH
		y1 := b.Min.Y + (y+1)*srcH/dstH
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := range dstW {
			x0 := b.Min.X + x*srcW/dstW
			x1 := b.Min.X + (x+1)*srcW/dstW
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var rSum, gSum, bSum, aSum, count uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, bl, a := src.At(sx, sy).RGBA()
					rSum += uint64(r)
					gSum += uint64(g)
					bSum += uint64(bl)
					aSum += uint64(a)
					count++
				}
			}
			rAvg := rSum / count
			gAvg := gSum / count
			bAvg := bSum / count
			aAvg := aSum / count
			invA := uint64(0xFFFF) - aAvg
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8((rAvg + invA) >> 8),
				G: uint8((gAvg + invA) >> 8),
				B: uint8((bAvg + invA) >> 8),
				A: 255,
			})
		}
	}
	return dst
}
