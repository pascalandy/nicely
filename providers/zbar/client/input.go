package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

// signatures lists the raster formats that the provider accepts. zbarimg would otherwise pick any reader
// of its image library from the name or the content, including ones that run other programs.
var signatures = []struct{ format, magic string }{
	{"png", "\x89PNG\r\n\x1a\n"},
	{"jpeg", "\xff\xd8\xff"},
	{"gif", "GIF87a"},
	{"gif", "GIF89a"},
	{"tiff", "II*\x00"},
	{"tiff", "MM\x00*"},
	{"bmp", "BM"},
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &PathError{Code: CodeFileNotFound, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{Code: CodePermissionDenied, Path: path}
	default:
		return &UsageError{Field: "input", Detail: err.Error()}
	}
}

func imageFormat(path string) (string, error) {
	if err := checkInput(path); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", &RuntimeError{Err: err}
	}
	defer func() { _ = file.Close() }()
	head := make([]byte, 12)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", &RuntimeError{Err: err}
	}
	head = head[:n]
	for _, s := range signatures {
		if bytes.HasPrefix(head, []byte(s.magic)) {
			return s.format, nil
		}
	}
	if n == 12 && string(head[:4]) == "RIFF" && string(head[8:]) == "WEBP" {
		return "webp", nil
	}
	return "", &PathError{Code: CodeUnsupportedFormat, Path: path}
}

// jpegComplete reports whether an end marker follows the last scan of a JPEG.
// zbarimg finds no code in a JPEG cut in half, and reports no error.
func jpegComplete(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, &RuntimeError{Err: err}
	}
	scan := bytes.LastIndex(data, []byte{0xff, 0xda})
	return scan >= 0 && bytes.LastIndex(data, []byte{0xff, 0xd9}) > scan, nil
}

// alias links the input under a plain name, because zbarimg reads prefixes in a path and
// writes it unescaped in its XML. The returned function removes the link.
func alias(path string) (string, func(), error) {
	target := path
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", nil, &RuntimeError{Err: err}
		}
		// Join would clean a ".." that follows a symlink.
		target = wd + "/" + path
	}
	dir, err := os.MkdirTemp("", "ncly-zbar-")
	if err != nil {
		return "", nil, &RuntimeError{Err: err}
	}
	remove := func() { _ = os.RemoveAll(dir) }
	link := filepath.Join(dir, "image")
	if err := os.Symlink(target, link); err != nil {
		remove()
		return "", nil, &RuntimeError{Err: err}
	}
	return link, remove, nil
}
