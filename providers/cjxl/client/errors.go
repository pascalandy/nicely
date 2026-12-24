package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own error codes, which the manifest declares.
const (
	CodeOutputConflict    contract.Code = "CJXL_OUTPUT_CONFLICT"
	CodeInvalidMedia      contract.Code = "CJXL_INVALID_MEDIA"
	CodeJPEGNotReversible contract.Code = "CJXL_JPEG_NOT_REVERSIBLE"
)

// WrapError carries an outcome that sdk/wrap already made, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "cjxl prerequisite or process outcome" }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed while the encoder ran.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InvalidMediaError reports an input that is damaged, or whose format the command does not take.
type InvalidMediaError struct{ Path string }

func (e *InvalidMediaError) Error() string { return "unreadable image: " + e.Path }

// NotReversibleError reports a JPEG that cjxl cannot promise to rebuild byte for byte.
type NotReversibleError struct{ Path string }

func (e *NotReversibleError) Error() string { return "JPEG cannot be rebuilt exactly: " + e.Path }

// InvalidError reports a path or a parameter that the caller must change.
type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

// stderrRules maps the diagnostics of cjxl 0.13.0 to typed errors. Each row names its saved source.
var stderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	// sources/cjxl-invalid-input.txt and sources/cjxl-truncated-png.txt
	{"Getting pixel data failed", func(p string) error { return &InvalidMediaError{Path: p} }},
	// sources/cjxl-truncated-jpeg-transcode.txt
	{"Error while decoding the JPEG image", func(p string) error { return &InvalidMediaError{Path: p} }},
	// sources/cjxl-jpeg-not-reversible.txt
	{"JPEG bitstream reconstruction data could not be created", func(p string) error { return &NotReversibleError{Path: p} }},
}

func mapStderr(path string, stderr []byte) error {
	for _, rule := range stderrRules {
		if strings.Contains(string(stderr), rule.pattern) {
			return rule.build(path)
		}
	}
	return errors.New("cjxl failed without a known diagnostic")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{Path: path}
	default:
		return err
	}
}
