// Package client runs OCRmyPDF on one local document.
package client

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrInvalid  = errors.New("invalid input or options")
	ErrConflict = errors.New("output changed")
	language    = regexp.MustCompile(`^[a-zA-Z0-9_]+(\+[a-zA-Z0-9_]+)*$`)
	pages       = regexp.MustCompile(`^[1-9][0-9]*(-([1-9][0-9]*|end))?(,[1-9][0-9]*(-([1-9][0-9]*|end))?)*$`)
)

func validPages(s string) bool {
	if !pages.MatchString(s) {
		return false
	}
	for _, span := range strings.Split(s, ",") {
		a, b, pair := strings.Cut(span, "-")
		first, err := strconv.Atoi(a)
		if err != nil {
			return false
		}
		if pair && b != "end" {
			last, err := strconv.Atoi(b)
			if err != nil || last < first {
				return false
			}
		}
	}
	return true
}

func arguments(f map[string]string) ([]string, error) {
	args := []string{"--no-overwrite", "--jobs", "1"}
	engine := "tesseract"
	if f["no-ocr"] == "true" || f["mode"] == "strip" {
		engine = "none"
	}
	if engine == "none" && (f["sidecar"] != "" || f["language"] != "" || f["mode"] == "redo" || f["mode"] == "force") {
		return nil, ErrInvalid
	}
	if v := f["language"]; v != "" && !language.MatchString(v) {
		return nil, ErrInvalid
	}
	if v := f["image-dpi"]; v != "" {
		dpi, err := strconv.Atoi(v)
		if err != nil || dpi < 1 {
			return nil, ErrInvalid
		}
	}
	if v := f["pages"]; v != "" && !validPages(v) {
		return nil, ErrInvalid
	}
	args = append(args, "--ocr-engine", engine)
	for _, k := range []string{"language", "image-dpi", "mode", "pages", "output-type", "optimize", "title", "author", "subject", "keywords"} {
		if v := f[k]; v != "" {
			args = append(args, "--"+k+"="+v)
		}
	}
	for _, k := range []string{"rotate-pages", "deskew", "clean", "clean-final"} {
		if f[k] == "true" {
			args = append(args, "--"+k)
		}
	}
	return args, nil
}
