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
	CodeImageInvalid      contract.Code = "IMG2PDF_IMAGE_INVALID"
	CodeArchiveUnsuitable contract.Code = "IMG2PDF_ARCHIVE_UNSUITABLE"
	CodeOutputConflict    contract.Code = "IMG2PDF_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// ImageError reports an image that cannot go into a PDF. Cause ends a catalog ID.
type ImageError struct{ Path, Cause string }

func (e *ImageError) Error() string { return "bad image: " + e.Path }

// ArchiveError reports a page that PDF/A-1b refuses. Cause ends a catalog ID.
type ArchiveError struct {
	Page  int
	Cause string
}

func (e *ArchiveError) Error() string { return "no PDF/A page: " + e.Cause }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// stderrRules holds the error lines of sources/img2pdf-experiments.txt. A row with an image blames
// the input, and another row blames a flag. Each cause and each hint ends a catalog ID.
var stderrRules = []struct {
	start string
	image bool
	hint  string
}{
	{"error: cannot read input image", true, "read"},
	{"error: image file is truncated", true, "read"},
	{"error: broken data stream", true, "read"},
	{"error: Missing dimensions", true, "read"},
	{"error: PIL is unable to preserve more than 8 bits", true, "depth"},
	{"error: decoder error", true, "read"},
	{"error: buffer overrun", true, "read"},
	{"error: not enough image data", true, "read"},
	{"error: failed to read next frame", true, "read"},
	{"error: Failed to decode frame", true, "read"},
	{"error: cannot identify image file", true, "read"},
	{"error: This function must not be called on images with alpha", true, "alpha"},
	{"error: Invalid rotation (", true, "rotation"},
	{"error: Unsupported flipped rotation mode (", true, "rotation"},
	{"error: Image size (", true, "limit"},
	{"error: one border dimension is larger than half", false, "border"},
	{"error: horizontal ", false, "border"},
	{"error: vertical ", false, "border"},
	{"error: jpeg can't be monochrome", false, "colorspace"},
}

func mapStderr(stderr []byte) error {
	for line := range strings.Lines(string(stderr)) {
		for _, rule := range stderrRules {
			switch {
			case !strings.HasPrefix(line, rule.start):
			case rule.image:
				return &ImageError{Cause: rule.hint}
			default:
				return invalid(rule.hint, "%s", strings.TrimSpace(strings.TrimPrefix(line, "error: ")))
			}
		}
	}
	return errors.New("img2pdf failed")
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
