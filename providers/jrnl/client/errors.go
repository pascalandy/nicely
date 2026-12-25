package client

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Codes that the provider owns.
const (
	CodeFileNotFound       contract.Code = "JRNL_FILE_NOT_FOUND"
	CodePermissionDenied   contract.Code = "JRNL_PERMISSION_DENIED"
	CodeInvalidConfig      contract.Code = "JRNL_INVALID_CONFIG"
	CodeUnknownJournal     contract.Code = "JRNL_UNKNOWN_JOURNAL"
	CodeUnsupportedJournal contract.Code = "JRNL_UNSUPPORTED_JOURNAL"
	CodeInvalidJournal     contract.Code = "JRNL_INVALID_JOURNAL"
	CodeDateNotRead        contract.Code = "JRNL_DATE_NOT_READ"
	CodeTextChanged        contract.Code = "JRNL_TEXT_CHANGED"
	CodeUnsafeRewrite      contract.Code = "JRNL_UNSAFE_REWRITE"
	CodeNoEntries          contract.Code = "JRNL_NO_ENTRIES"
	CodeStarredXML         contract.Code = "JRNL_STARRED_XML"
	CodeLossyFormat        contract.Code = "JRNL_LOSSY_FORMAT"
	CodeOutputConflict     contract.Code = "JRNL_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports a refusal about one path, journal, or value, under the code that names its fix.
type SubjectError struct {
	Code    contract.Code
	Subject string
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// OverwriteRequiredError reports data that the call would replace without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of jrnl. sources/jrnl-experiments.txt shows no failure of jrnl
// that a caller could fix and that the checks before the run do not refuse already.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "jrnl failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

var errShape = &RuntimeError{Err: errors.New("unexpected output")}

// checkFile refuses an input that is missing, unreadable, or no regular file.
func checkFile(field, path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &SubjectError{Code: CodeFileNotFound, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	default:
		return &UsageError{Field: field, Detail: err.Error()}
	}
}
