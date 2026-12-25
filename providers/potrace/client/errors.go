package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid   contract.Code = "POTRACE_INPUT_INVALID"
	CodeMultipleImages contract.Code = "POTRACE_MULTIPLE_IMAGES"
	CodeOutputConflict contract.Code = "POTRACE_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// BitmapError reports a file that potrace cannot read whole. Cause ends a catalog ID.
type BitmapError struct{ Path, Cause string }

func (e *BitmapError) Error() string { return "bad bitmap: " + e.Path }

// MultipleImagesError reports a file of several images for a command that draws one.
type MultipleImagesError struct {
	Path  string
	Count int
}

func (e *MultipleImagesError) Error() string { return "several images: " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// bitmapErrors holds the start of each line of sources/potrace-experiments.txt that blames the input.
// potrace exits 0 for the truncated and the trailing case, so any text on stderr fails the call.
var bitmapErrors = []struct{ before, after, cause string }{
	{"potrace: ", ": empty file", "empty"},
	{"potrace: ", ": file format not recognized", "format"},
	{"potrace: ", ": file format error: ", "format"},
	{"potrace: warning: ", ": premature end of file", "truncated"},
	{"potrace: ", ": warning: junk at end of file", "trailing"},
}

func mapStderr(path string, stderr []byte) error {
	for _, row := range bitmapErrors {
		if strings.HasPrefix(string(stderr), row.before+platform.FileArg(path)+row.after) {
			return &BitmapError{path, row.cause}
		}
	}
	return errors.New("potrace failed")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}
