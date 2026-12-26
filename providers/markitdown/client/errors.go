package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound      contract.Code = "MARKITDOWN_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "MARKITDOWN_PERMISSION_DENIED"
	CodeUnsupportedFormat contract.Code = "MARKITDOWN_UNSUPPORTED_FORMAT"
	CodeMediaInput        contract.Code = "MARKITDOWN_MEDIA_INPUT"
	CodeInvalidInput      contract.Code = "MARKITDOWN_INVALID_INPUT"
	CodeProtected         contract.Code = "MARKITDOWN_PROTECTED"
	CodeLimitExceeded     contract.Code = "MARKITDOWN_LIMIT_EXCEEDED"
	CodeEmptyOutput       contract.Code = "MARKITDOWN_EMPTY_OUTPUT"
	CodeOutputConflict    contract.Code = "MARKITDOWN_OUTPUT_CONFLICT"
	// CodeMissingExtra stands for PREREQ_MISSING with the hint to install the extra [all].
	CodeMissingExtra = contract.PrereqMissing

	// WarnSkippedFiles tells that the tool left out files of an archive.
	WarnSkippedFiles contract.Code = "MARKITDOWN_SKIPPED_FILES"
	// WarnPlainText tells that the tool dropped the structure of a deeply nested page.
	WarnPlainText contract.Code = "MARKITDOWN_PLAIN_TEXT"
	// WarnRoundedNumbers tells that numbers of a workbook can have lost digits.
	WarnRoundedNumbers contract.Code = "MARKITDOWN_ROUNDED_NUMBERS"
)

// OutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports one refused file. Subject is its path, or its name in an archive.
type SubjectError struct {
	Code    contract.Code
	Subject string
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. HintKey selects its message and its hint.
type UsageError struct{ HintKey, Value string }

func (e *UsageError) Error() string { return e.HintKey + ": " + e.Value }

// RuntimeError reports an unexpected failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "markitdown: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// failures maps the traceback of markitdown to a code, in order.
// Each pattern comes from sources/markitdown-experiments.txt, sources/markitdown-exceptions.txt, or sources/markitdown-more.txt.
var failures = []struct {
	pattern string
	code    contract.Code
}{
	{"MemoryError", contract.Runtime},
	{"markitdown._exceptions.ArchiveLimitExceeded: ", CodeLimitExceeded},
	{"markitdown._exceptions.ResourceLimitExceeded: ", CodeLimitExceeded},
	{" threw MissingDependencyException ", CodeMissingExtra},
	{" threw PDFPasswordIncorrect ", CodeProtected},
	{"Workbook is encrypted", CodeProtected},
	{"markitdown._exceptions.UnsupportedFormatException: ", CodeUnsupportedFormat},
	{"markitdown._exceptions.FileConversionException: ", CodeInvalidInput},
}

func mapFailure(subject string, stdout, stderr []byte, charset string) error {
	// The check of the hints prints its message on stdout, before any conversion.
	if charset != "" && strings.HasPrefix(string(stdout), "Invalid charset: ") {
		return &UsageError{HintKey: "charset", Value: charset}
	}
	text := string(stderr)
	for _, f := range failures {
		if !strings.Contains(text, f.pattern) {
			continue
		}
		if f.code == contract.Runtime {
			break
		}
		return &SubjectError{Code: f.code, Subject: subject}
	}
	return &RuntimeError{Err: fmt.Errorf("unknown failure")}
}
