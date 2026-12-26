package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own error codes, which the manifest declares.
const (
	CodeInvalidImage   contract.Code = "GIFSICLE_INVALID_IMAGE"
	CodeFrameNotFound  contract.Code = "GIFSICLE_FRAME_NOT_FOUND"
	CodeColorNotFound  contract.Code = "GIFSICLE_COLOR_NOT_FOUND"
	CodeTooComplex     contract.Code = "GIFSICLE_TOO_COMPLEX"
	CodeTooLarge       contract.Code = "GIFSICLE_TOO_LARGE"
	CodeOutputConflict contract.Code = "GIFSICLE_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that is already made, such as PREREQ_MISSING, a signal, or a declined question.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "gifsicle did not run to its end" }

// OverwriteRequiredError means that a file stands at an output path.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError means that an output changed during the run.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

// ImageError means that an input is no complete GIF.
type ImageError struct{ Path string }

func (e *ImageError) Error() string { return "no complete GIF: " + e.Path }

// FrameError means that an input has no such frame.
type FrameError struct {
	Path, Frame string
	Count       int
}

func (e *FrameError) Error() string { return "no frame " + e.Frame }

// ColorError means that no color table of the input holds the color.
type ColorError struct{ Path, Color string }

func (e *ColorError) Error() string { return "no color " + e.Color }

// ComplexError means that gifsicle cannot turn the frames into whole pictures.
type ComplexError struct{ Path string }

func (e *ComplexError) Error() string { return "too complex to unoptimize: " + e.Path }

// LargeError means that an input or its result passes the budget.
type LargeError struct{ Path string }

func (e *LargeError) Error() string { return "too large: " + e.Path }

// InvalidError means that a value of the request is wrong. Hint names the entry of the catalog that fixes it.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

func invalid(hint, format string, values ...any) error {
	return &InvalidError{Hint: hint, Detail: fmt.Sprintf(format, values...)}
}

// stderrRules holds the messages of gifsicle that mean a refusal. gifsicle gives the first two with exit 0.
// Each text is in sources/gifsicle-experiments.txt. The inputs are private copies, so no message holds a name of the caller.
var stderrRules = []struct {
	text  string
	build func(path string) error
}{
	{"too complex to unoptimize", func(p string) error { return &ComplexError{p} }},
	{"background color not in colormap", func(p string) error { return &ColorError{Path: p} }},
	{"image is too large", func(p string) error { return &LargeError{p} }},
	{" too large\n", func(p string) error { return &LargeError{p} }},
}

func mapEnd(path string, exit int, stderr string) error {
	for _, rule := range stderrRules {
		if strings.Contains(stderr, rule.text) {
			return rule.build(path)
		}
	}
	if exit != 0 {
		return fmt.Errorf("gifsicle failed with exit %d", exit)
	}
	return nil
}

func mapOutput(path string, forced bool, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged), forced && errors.Is(err, fs.ErrExist):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}
