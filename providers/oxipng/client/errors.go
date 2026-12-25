// Package client runs oxipng through sdk/wrap on private copies, and decodes each result before its publication.
package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound     contract.Code = "OXIPNG_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "OXIPNG_PERMISSION_DENIED"
	CodeInvalidPNG       contract.Code = "OXIPNG_INVALID_PNG"
	CodeBadChecksum      contract.Code = "OXIPNG_BAD_CHECKSUM"
	CodeTooLarge         contract.Code = "OXIPNG_TOO_LARGE"
	CodeOutputConflict   contract.Code = "OXIPNG_OUTPUT_CONFLICT"
)

// WrapError carries an outcome of the SDK, such as a missing program or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// PathError refuses one file. Code is an own code, or CONFIRMATION_REQUIRED for an occupied output.
type PathError struct {
	Code contract.Code
	Path string
}

func (e *PathError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// DamageError reports a result of oxipng that shows another image. It is never published.
type DamageError struct{ Path string }

func (e *DamageError) Error() string { return "oxipng changed the image " + e.Path }

// InvalidError refuses a value of the call. Hint names the catalog entry that says what to change.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{Hint: hint, Detail: fmt.Sprintf(format, args...)}
}

// drift reports an answer or a result of oxipng that breaks its documented behavior.
func drift(what string) error { return errors.New("oxipng gave an unknown result: " + what) }

// mapInput maps a failure to read a file or a folder of the caller.
func mapInput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &PathError{CodeFileNotFound, path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, path}
	}
	return invalid("input", "%s", err)
}

// toolErrors maps the error texts of oxipng 10.2.1. Each one is in sources/oxipng-experiments.txt.
var toolErrors = []struct {
	pattern string
	build   func(path string) error
}{
	{"not a png file", func(p string) error { return &PathError{CodeInvalidPNG, p} }},
	{"the file is truncated", func(p string) error { return &PathError{CodeInvalidPNG, p} }},
	{"unable to read png file", func(p string) error { return &PathError{CodeInvalidPNG, p} }},
	{"crc mismatch", func(p string) error { return &PathError{CodeBadChecksum, p} }},
	{"would exceed the maximum size", func(p string) error { return &PathError{CodeTooLarge, p} }},
	{"would be invalidated by any file changes", func(p string) error {
		return invalid("fragile", "--keep names a chunk of %s that no changed file can keep", p)
	}},
}

func mapTool(path, message string) error {
	message = strings.ToLower(message)
	for _, row := range toolErrors {
		if strings.Contains(message, row.pattern) {
			return row.build(path)
		}
	}
	return drift("an unmapped error")
}
