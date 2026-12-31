package client

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebPValidationAndThumbnailPreference(t *testing.T) {
	libDir := t.TempDir()
	infoDir := filepath.Join(libDir, "images", "W1.info")
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Corrupt RIFF....WEBP payload must be rejected when read directly.
	if err := os.WriteFile(filepath.Join(infoDir, "bad.webp"), []byte("RIFF\x00\x00\x00\x00WEBPgarbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	item := EagleItem{ID: "W1", Name: "bad", Ext: "webp"}
	if _, err := LoadImageDataURL(t.Context(), libDir, item, "original", 1024, nil); err == nil {
		t.Fatal("expected corrupt WebP payload to be rejected")
	}

	// Valid WebP prefers Eagle PNG thumbnail in auto mode so it can be downscaled.
	thumb := image.NewRGBA(image.Rect(0, 0, 40, 20))
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, thumb); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(infoDir, "bad_thumbnail.png"), pngBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	url, err := LoadImageDataURL(t.Context(), libDir, item, "auto", 1024, nil)
	if err != nil {
		t.Fatalf("auto WebP with thumbnail failed: %v", err)
	}
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("expected PNG thumbnail data URL in auto mode, got %q", url[:min(30, len(url))])
	}
}

func TestEXIFOrientationAndAlphaCompositing(t *testing.T) {
	libDir := t.TempDir()
	infoDir := filepath.Join(libDir, "images", "E1.info")
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Create a 1200x600 JPEG with EXIF Orientation 6 (rotate 90 CW -> 600x1200 -> downscaled 512x1024).
	src := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	var jpgBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, src, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	withEXIF := injectEXIFOrientation(jpgBuf.Bytes(), 6)
	if err := os.WriteFile(filepath.Join(infoDir, "photo.jpg"), withEXIF, 0o600); err != nil {
		t.Fatal(err)
	}
	dataURL, err := LoadImageDataURL(t.Context(), libDir, EagleItem{ID: "E1", Name: "photo", Ext: "jpg"}, "original", 1024, nil)
	if err != nil {
		t.Fatalf("EXIF JPEG load failed: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.SplitN(dataURL, ",", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 512 || cfg.Height != 1024 {
		t.Fatalf("expected rotated 512x1024, got %dx%d", cfg.Width, cfg.Height)
	}

	// Transparent PNG downscaled to JPEG must composite on white, not black.
	alphaDir := filepath.Join(libDir, "images", "A1.info")
	if err := os.MkdirAll(alphaDir, 0o700); err != nil {
		t.Fatal(err)
	}
	transparent := image.NewNRGBA(image.Rect(0, 0, 1200, 1200))
	transparent.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	var aBuf bytes.Buffer
	if err := png.Encode(&aBuf, transparent); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaDir, "logo.png"), aBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	aURL, err := LoadImageDataURL(t.Context(), libDir, EagleItem{ID: "A1", Name: "logo", Ext: "png"}, "original", 512, nil)
	if err != nil {
		t.Fatalf("alpha PNG load failed: %v", err)
	}
	aRaw, err := base64.StdEncoding.DecodeString(strings.SplitN(aURL, ",", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(aRaw))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := decoded.At(0, 0).RGBA()
	if r < 0xF000 || g < 0xF000 || b < 0xF000 {
		t.Fatalf("expected white background for transparent pixel, got RGB=(%x,%x,%x)", r, g, b)
	}

	// Small 20x20 transparent PNG also composites alpha over white.
	smallDir := filepath.Join(libDir, "images", "A2.info")
	if err := os.MkdirAll(smallDir, 0o700); err != nil {
		t.Fatal(err)
	}
	smallPNG := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	var sBuf bytes.Buffer
	if err := png.Encode(&sBuf, smallPNG); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(smallDir, "icon.png"), sBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	sURL, err := LoadImageDataURL(t.Context(), libDir, EagleItem{ID: "A2", Name: "icon", Ext: "png"}, "original", 1024, nil)
	if err != nil {
		t.Fatalf("small alpha PNG load failed: %v", err)
	}
	sRaw, err := base64.StdEncoding.DecodeString(strings.SplitN(sURL, ",", 2)[1])
	if err != nil {
		t.Fatal(err)
	}
	sDecoded, _, err := image.Decode(bytes.NewReader(sRaw))
	if err != nil {
		t.Fatal(err)
	}
	sr, sg, sb, sa := sDecoded.At(0, 0).RGBA()
	if sr < 0xF000 || sg < 0xF000 || sb < 0xF000 || sa != 0xFFFF {
		t.Fatalf("expected opaque white pixel on small PNG, got RGBA=(%x,%x,%x,%x)", sr, sg, sb, sa)
	}
}

func injectEXIFOrientation(jpg []byte, orientation uint16) []byte {
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))
	_ = binary.Write(&tiff, binary.BigEndian, orientation)
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(jpg[:2])
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(jpg[2:])
	return out.Bytes()
}
