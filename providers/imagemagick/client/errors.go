package client

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeOutputConflict contract.Code = "IMAGEMAGICK_OUTPUT_CONFLICT"
	CodeImageInvalid   contract.Code = "IMAGEMAGICK_IMAGE_INVALID"
	CodeSizeMismatch   contract.Code = "IMAGEMAGICK_SIZE_MISMATCH"
	CodeScriptInvalid  contract.Code = "IMAGEMAGICK_SCRIPT_INVALID"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// ImageError reports an input that magick cannot decode whole.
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

// stderrRules maps the texts of sources/magick-experiments.txt that a request causes.
// Each input was decoded before, so any other text is a failure of magick.
var stderrRules = []struct{ text, hint string }{
	{"unrecognized color `", "color"},
	{"geometry does not contain image", "crop"},
	{"negative or zero image size", "resize"},
	{"encoder could not be opened with the given parameters", "side"},
	{"no images found for operation `", "images"},
	{"no images for write", "images"},
	{"no encode delegate for this image format", "delegate"},
	{"no decode delegate for this image format", "delegate"},
}

// harmless holds the texts that magick prints although its result is right. libpng warns about a part that it leaves out, such as a
// damaged color profile, and still decodes every pixel. compare prints its number before such a text on the same line.
// Without colors.xml, magick takes the color from its built-in list, as sources/magick-config-experiments.txt shows.
var harmless = regexp.MustCompile("[a-z]+: ([^\n]* @ warning/png\\.c/MagickPNGWarningHandler/|unable to access configure file `colors\\.xml' @ warning/)[^\n]*\n?")

// complaints gives what magick printed about a failure.
func complaints(stderr []byte) string {
	return strings.TrimSpace(harmless.ReplaceAllString(string(stderr), ""))
}

func mapStderr(stderr string) error {
	for _, rule := range stderrRules {
		if strings.Contains(stderr, rule.text) {
			return invalid(rule.hint, "magick refused the value")
		}
	}
	return errors.New("magick failed")
}
