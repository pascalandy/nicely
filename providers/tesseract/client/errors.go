package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound        contract.Code = "TESSERACT_FILE_NOT_FOUND"
	CodePermissionDenied    contract.Code = "TESSERACT_PERMISSION_DENIED"
	CodeInvalidImage        contract.Code = "TESSERACT_INVALID_IMAGE"
	CodeLanguageUnavailable contract.Code = "TESSERACT_LANGUAGE_UNAVAILABLE"
	CodeEmptyOutput         contract.Code = "TESSERACT_EMPTY_OUTPUT"
	CodeOutputConflict      contract.Code = "TESSERACT_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or signal cancellation.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// FileNotFoundError reports a missing local input file.
type FileNotFoundError struct{ Path string }

func (e *FileNotFoundError) Error() string { return fmt.Sprintf("missing file: %s", e.Path) }

// PermissionDeniedError reports an unreadable input file.
type PermissionDeniedError struct{ Path string }

func (e *PermissionDeniedError) Error() string { return fmt.Sprintf("permission denied: %s", e.Path) }

// InvalidImageError reports an input that tesseract cannot read as an image.
type InvalidImageError struct{ Path string }

func (e *InvalidImageError) Error() string { return fmt.Sprintf("not an image: %s", e.Path) }

// LanguageUnavailableError reports a requested language that tesseract cannot load.
type LanguageUnavailableError struct{}

func (e *LanguageUnavailableError) Error() string { return "language data is not installed" }

// EmptyOutputError reports an OCR run that produced no bytes, which FileOutput does not publish.
type EmptyOutputError struct{ Path string }

func (e *EmptyOutputError) Error() string { return fmt.Sprintf("empty OCR output: %s", e.Path) }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return fmt.Sprintf("output exists: %s", e.Path) }

// OutputConflictError reports that an authorized replacement target changed mid-run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return fmt.Sprintf("output conflict: %s", e.Path) }

// UsageError reports an invalid argument or flag value before tesseract runs.
type UsageError struct {
	HintKey string
	MsgKey  string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected or unmapped tesseract failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "tesseract runtime error"
	}
	return e.Err.Error()
}

// stderrRules maps the observed Tesseract 5.5.5 diagnostics of intake facts 6 and 7 to typed errors.
// The first match wins, and an unmatched failure is RUNTIME.
var stderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	{"failed loading language", func(string) error { return &LanguageUnavailableError{} }},
	{"cannot be read", func(p string) error { return &InvalidImageError{Path: p} }},
	{"cannot read input file", func(p string) error { return &FileNotFoundError{Path: p} }},
}

// hasLanguageFailure reports the partial-language warning that tesseract prints with exit 0.
func hasLanguageFailure(stderr []byte) bool {
	return strings.Contains(strings.ToLower(string(stderr)), "failed loading language")
}

func mapStderr(path string, stderr []byte) error {
	lower := strings.ToLower(string(stderr))
	for _, rule := range stderrRules {
		if strings.Contains(lower, rule.pattern) {
			return rule.build(path)
		}
	}
	return &RuntimeError{}
}
