package client

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// Options holds the flags as the caller wrote them. An empty value keeps the default of heif-dec.
type Options struct{ Quality, Decoder, Upsampling, Compression, Background string }

// layout holds the checked options. The program writes files of the kind stage.
type layout struct {
	format, stage string
	args          []string
}

var formats = map[string]string{".jpg": "jpeg", ".jpeg": "jpeg", ".png": "png", ".tif": "tiff", ".tiff": "tiff", ".webp": "webp", ".y4m": "y4m"}

var stages = map[string]string{"jpeg": "jpg", "png": "png", "tiff": "tif", "webp": "webp", "y4m": "y4m"}

// verbArgs selects the job. A job without an image format takes the plainest image, which is thrown away.
var verbArgs = map[string][]string{
	"convert":   nil,
	"frames":    {"--sequence", "--ignore-editlist"},
	"tiles":     {"--tiles"},
	"auxiliary": {"--with-aux"},
	"exif":      {"--with-exif", "--skip-exif-offset"},
	"xmp":       {"--with-xmp"},
	"item":      nil,
}

func whole(name, value string, high int) error {
	if n, err := strconv.Atoi(value); err != nil || n < 0 || n > high || strconv.Itoa(n) != value {
		return invalid("range", "--%s must be a whole number from 0 to %d", name, high)
	}
	return nil
}

func (r Request) layout() (layout, error) {
	l := layout{format: r.Verb, stage: "y4m", args: append([]string{}, verbArgs[r.Verb]...)}
	switch r.Verb {
	case "exif", "xmp":
		return l, nil
	case "item":
		if r.Type == "" || strings.ContainsFunc(r.Type, func(c rune) bool { return c == unicode.ReplacementChar || !unicode.IsPrint(c) }) {
			return l, invalid("type", "the content type is empty or not printable")
		}
		l.args = append(l.args, "--extract-mime-item="+r.Type)
		return l, nil
	}
	l.format = formats[strings.ToLower(filepath.Ext(r.Output))]
	if l.format == "" {
		return l, invalid("format", "the output extension names no known image format")
	}
	l.stage = stages[l.format]
	lossy := l.format == "jpeg" || l.format == "webp"
	switch {
	case r.Quality != "" && !lossy:
		return l, invalid("quality", "--quality has no effect on this format")
	case r.Compression != "" && l.format != "png":
		return l, invalid("compression", "--png-compression-level needs a PNG output")
	case r.Background != "" && l.format != "jpeg" && l.format != "y4m":
		return l, invalid("background", "--background has no effect on a format that keeps transparency")
	}
	if r.Quality != "" {
		if err := whole("quality", r.Quality, 100); err != nil {
			return l, err
		}
	}
	if r.Compression != "" {
		if err := whole("png-compression-level", r.Compression, 9); err != nil {
			return l, err
		}
	}
	for _, f := range []struct{ name, value string }{
		{"quality", r.Quality},
		{"decoder", r.Decoder},
		{"chroma-upsampling", r.Upsampling},
		{"png-compression-level", r.Compression},
		{"transparency-composition-mode", r.Background},
	} {
		if f.value != "" {
			l.args = append(l.args, "--"+f.name+"="+f.value)
		}
	}
	return l, nil
}
