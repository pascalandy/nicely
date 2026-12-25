package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound      contract.Code = "ZBAR_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "ZBAR_PERMISSION_DENIED"
	CodeUnsupportedFormat contract.Code = "ZBAR_UNSUPPORTED_FORMAT"
	CodeInvalidImage      contract.Code = "ZBAR_INVALID_IMAGE"
	CodeNoCode            contract.Code = "ZBAR_NO_CODE"
	CodeMultipleCodes     contract.Code = "ZBAR_MULTIPLE_CODES"
	CodeOutputConflict    contract.Code = "ZBAR_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// PathError reports a refusal about one path, under the code that names its fix.
type PathError struct {
	Code contract.Code
	Path string
}

func (e *PathError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// MultipleCodesError reports an image that holds more than one code where one is needed.
type MultipleCodesError struct {
	Path  string
	Count int
}

func (e *MultipleCodesError) Error() string { return fmt.Sprintf("%d codes in %s", e.Count, e.Path) }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of zbarimg that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "zbarimg failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// stderrRules maps the messages that sources/zbarimg-experiments.txt records.
var stderrRules = []struct {
	pattern string
	code    contract.Code
}{
	{"unable to open file", CodePermissionDenied},
	{"improper image header", CodeInvalidImage},
	{"insufficient image data", CodeInvalidImage},
	{"read exception", CodeInvalidImage},
	{"corrupt image", CodeInvalidImage},
	{"unexpected end-of-file", CodeInvalidImage},
	{"no data returned", CodeInvalidImage},
	{"incorrect data check", CodeInvalidImage},
	{"can not read tiff directory", CodeInvalidImage},
	{"not a jpeg file", CodeInvalidImage},
}

func mapStderr(path string, exit int, stderr []byte) error {
	if exit == 1 {
		lower := strings.ToLower(string(stderr))
		for _, rule := range stderrRules {
			if strings.Contains(lower, rule.pattern) {
				return &PathError{Code: rule.code, Path: path}
			}
		}
	}
	return &RuntimeError{Err: fmt.Errorf("unmapped exit %d", exit)}
}
