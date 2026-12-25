package client

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own error codes, which the manifest declares.
const (
	CodeInvalidImage   contract.Code = "PNGQUANT_INVALID_IMAGE"
	CodeAnimated       contract.Code = "PNGQUANT_ANIMATED"
	CodeQualityTooLow  contract.Code = "PNGQUANT_QUALITY_TOO_LOW"
	CodeNotSmaller     contract.Code = "PNGQUANT_NOT_SMALLER"
	CodeOutputConflict contract.Code = "PNGQUANT_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that sdk/wrap already made, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "pngquant prerequisite or process outcome" }

// InvalidError reports what the caller must change: the "input", the "output" or the "settings".
type InvalidError struct {
	Part, Path string
	Cause      error
}

func (e *InvalidError) Error() string { return e.Cause.Error() }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed while pngquant ran.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InvalidImageError reports an input that is no complete PNG.
type InvalidImageError struct{ Path string }

func (e *InvalidImageError) Error() string { return "unreadable PNG: " + e.Path }

// AnimatedError reports an animated PNG, of which pngquant would keep one frame.
type AnimatedError struct{ Path string }

func (e *AnimatedError) Error() string { return "animated PNG: " + e.Path }

// QualityError reports a result below the lowest quality that the caller accepts.
type QualityError struct{ Path string }

func (e *QualityError) Error() string { return "quality below the minimum: " + e.Path }

// NotSmallerError reports a result whose size does not justify its loss.
type NotSmallerError struct{ Path string }

func (e *NotSmallerError) Error() string { return "result is not small enough: " + e.Path }

// exitRules maps the exits of pngquant 3.0.3. Its stderr repeats the name of the input,
// so the exit is the safer signal. Each row names its section of sources/pngquant-experiments.txt.
var exitRules = map[int]func(path string) error{
	// Damaged input
	25: func(p string) error { return &InvalidImageError{Path: p} },
	// Refusals of a result
	98: func(p string) error { return &NotSmallerError{Path: p} },
	99: func(p string) error { return &QualityError{Path: p} },
}

func mapExit(path string, exit int) error {
	if exit == 0 {
		return nil
	}
	if build, ok := exitRules[exit]; ok {
		return build(path)
	}
	return fmt.Errorf("pngquant failed with exit %d", exit)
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
