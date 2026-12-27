package client

import (
	"archive/zip"
	"bytes"
	"compress/zlib"
	"fmt"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

func pack(dir, ext, stage string) (int, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "slide.*."+ext))
	if err != nil || len(paths) == 0 {
		return 0, errFormat
	}
	f, err := os.Create(stage)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	w := zip.NewWriter(f)
	for i := range paths {
		name := fmt.Sprintf("slide.%03d.%s", i+1, ext)
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return 0, err
		}
		entry, err := w.Create(name)
		if err != nil {
			return 0, err
		}
		if _, err = entry.Write(b); err != nil {
			return 0, err
		}
	}
	return len(paths), w.Close()
}

func (r request) validate(b []byte, count int) error {
	if r.verb == "images" || r.ext == "pptx" {
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil || !bytes.HasSuffix(b, []byte{0, 0}) || len(b) < 22 || string(b[len(b)-22:len(b)-18]) != "PK\x05\x06" {
			return errFormat
		}
		if r.verb == "images" && len(z.File) != count {
			return errFormat
		}
		presentation, slide := false, false
		for _, f := range z.File {
			stream, err := f.Open()
			if err != nil {
				return err
			}
			data, err := io.ReadAll(stream)
			_ = stream.Close()
			if err != nil {
				return err
			}
			if r.verb == "images" {
				if err := validImage(r.ext, data); err != nil {
					return err
				}
			} else {
				presentation = presentation || f.Name == "ppt/presentation.xml" && bytes.Contains(data, []byte("<p:presentation"))
				slide = slide || f.Name == "ppt/slides/slide1.xml" && bytes.Contains(data, []byte("<p:sld"))
			}
		}
		if r.ext == "pptx" && (!presentation || !slide) {
			return errFormat
		}
		return nil
	}
	switch r.ext {
	case "html":
		if utf8.Valid(b) && bytes.HasPrefix(b, []byte("<!DOCTYPE html>")) && bytes.Contains(b, []byte("<section")) && bytes.HasSuffix(bytes.TrimSpace(b), []byte("</html>")) {
			return nil
		}
	case "pdf":
		if bytes.HasPrefix(b, []byte("%PDF-")) && hasPage(b) && bytes.HasSuffix(bytes.TrimSpace(b), []byte("%%EOF")) {
			return nil
		}
	case "txt":
		if utf8.Valid(b) && !bytes.Contains(b, []byte{0}) && len(b) > 0 {
			return nil
		}
	default:
		return validImage(r.ext, b)
	}
	return errFormat
}

func validImage(ext string, b []byte) error {
	src := bytes.NewReader(b)
	if ext == "png" {
		if _, err := png.Decode(src); err == nil && src.Len() == 0 {
			return nil
		}
	} else if _, err := jpeg.Decode(src); err == nil && bytes.HasSuffix(b, []byte{255, 217}) {
		return nil
	}
	return errFormat
}

var pageType = regexp.MustCompile(`/Type[\x00\t\n\f\r ]*/Page(?:[\x00\t\n\f\r ()<>\[\]{}/%]|$)`)

// Marp writes the page dictionary inside a compressed PDF object stream.
func hasPage(b []byte) bool {
	if pageType.Match(b) {
		return true
	}
	for _, part := range bytes.Split(b, []byte("/Type /ObjStm"))[1:] {
		_, stream, ok := bytes.Cut(part, []byte("stream\n"))
		if !ok {
			continue
		}
		reader, err := zlib.NewReader(bytes.NewReader(stream))
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(reader, 32<<20))
		_ = reader.Close()
		if err == nil && pageType.Match(data) {
			return true
		}
	}
	return false
}
