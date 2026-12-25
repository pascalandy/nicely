package client

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeOutputConflict contract.Code = "GRAPHICSMAGICK_OUTPUT_CONFLICT"
	CodeImageInvalid   contract.Code = "GRAPHICSMAGICK_IMAGE_INVALID"
	CodeSizeMismatch   contract.Code = "GRAPHICSMAGICK_SIZE_MISMATCH"
	CodeScriptInvalid  contract.Code = "GRAPHICSMAGICK_SCRIPT_INVALID"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// ImageError reports an input that gm cannot decode whole.
type ImageError struct{ Path string }

func (e *ImageError) Error() string { return "bad image: " + e.Path }

// SizeError reports images whose sizes must be equal.
type SizeError struct{}

func (e *SizeError) Error() string { return "the images have different sizes" }

// ScriptError reports the place of a script that the provider refuses.
type ScriptError struct {
	Line   int
	Detail string
}

func (e *ScriptError) Error() string { return fmt.Sprintf("line %d: %s", e.Line, e.Detail) }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// stderrRules maps the texts of sources/gm-experiments.txt that an option causes.
// Each input was decoded before, so any other text is a failure of gm.
var stderrRules = []struct{ text, hint string }{
	{"Unrecognized color (", "color"},
	{"geometry does not contain image", "crop"},
	{"geometry dimensions are zero", "crop"},
	{"Non-zero width and height required", "resize"},
	{"Negative or zero image size", "resize"},
	{"Image sequence is required", "several"},
	{"image smaller than radius", "radius"},
	{"image widths or heights differ", "sizes"},
}

// harmless holds the texts that gm prints for a whole image: libpng ignores a damaged color profile, or a wrong background color.
var harmless = regexp.MustCompile(`(?m)^(\S*gm )?[a-z ]+: (iCCP: |Invalid background palette index )[^\n]*\n?`)

// complaints gives what gm printed about a failure.
func complaints(stderr []byte) string {
	return strings.TrimSpace(harmless.ReplaceAllString(string(stderr), ""))
}

func mapStderr(stderr string) error {
	for _, rule := range stderrRules {
		if !strings.Contains(stderr, rule.text) {
			continue
		}
		if rule.hint == "sizes" {
			return &SizeError{}
		}
		return invalid(rule.hint, "gm refused the value")
	}
	return errors.New("gm failed")
}
