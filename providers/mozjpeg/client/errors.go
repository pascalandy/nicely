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
	CodeOutputConflict contract.Code = "MOZJPEG_OUTPUT_CONFLICT"
	CodeInvalidMedia   contract.Code = "MOZJPEG_INVALID_MEDIA"
)

// WrapError carries an outcome that sdk/wrap already made, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "mozjpeg prerequisite or process outcome" }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed while the encoder ran.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InvalidMediaError reports an input that is damaged, or whose format the command does not take.
type InvalidMediaError struct{ Path string }

func (e *InvalidMediaError) Error() string { return "unreadable image: " + e.Path }

// InvalidError reports a path or a parameter that the caller must change.
type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

// Diagnostics recorded in sources/help.txt and intake.toml experiments with MozJPEG 4.1.5.
var invalidMedia = []string{"Empty input file", "Not a PPM/PGM file", "MozJPEG can't read the image", "Not a JPEG file", "Premature end of JPEG file", "Premature end of input file", "Unable to read PNG file", "transformation is not perfect"}

func mapStderr(path string, stderr []byte) error {
	for _, pattern := range invalidMedia {
		if strings.Contains(string(stderr), pattern) {
			return &InvalidMediaError{path}
		}
	}
	return errors.New("unrecognized MozJPEG failure")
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
