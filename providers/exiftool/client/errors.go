// Package client wraps ExifTool behind typed requests, errors, and safe file publication.
package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeFileNotFound      contract.Code = "EXIFTOOL_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "EXIFTOOL_PERMISSION_DENIED"
	CodeInvalidFile       contract.Code = "EXIFTOOL_INVALID_FILE"
	CodeUnsupportedFormat contract.Code = "EXIFTOOL_UNSUPPORTED_FORMAT"
	CodeTagInvalid        contract.Code = "EXIFTOOL_TAG_INVALID"
	CodeTagNotFound       contract.Code = "EXIFTOOL_TAG_NOT_FOUND"
	CodeNoChange          contract.Code = "EXIFTOOL_NO_CHANGE"
	CodeTrackInvalid      contract.Code = "EXIFTOOL_TRACK_INVALID"
	CodeImportInvalid     contract.Code = "EXIFTOOL_IMPORT_INVALID"
	CodeOutputConflict    contract.Code = "EXIFTOOL_OUTPUT_CONFLICT"
	CodePositionLeft      contract.Code = "EXIFTOOL_POSITION_LEFT"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is one failure of a call. Reason names its catalog messages, and Value what the caller gave.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return e.Reason + ": " + e.Value }

func usage(reason, value string) error {
	return &Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

func runtimeError(input string) error {
	return &Error{Code: contract.Runtime, Reason: "runtime", Value: input}
}

func tagInvalid(value string) error {
	return &Error{Code: CodeTagInvalid, Reason: "tag_invalid", Value: value}
}

func tagNotFound(value string) error {
	return &Error{Code: CodeTagNotFound, Reason: "tag_not_found", Value: value}
}

func invalidFile(path string) error {
	return &Error{Code: CodeInvalidFile, Reason: "invalid_file", Value: path}
}

// messageRules maps the messages of ExifTool 13.68 that intake.toml records under
// exit-lies and the exit 1 patterns. The first match wins.
var messageRules = []struct {
	pattern, reason string
	code            contract.Code
}{
	{"can't write ", "unsupported_format", CodeUnsupportedFormat},
	{"nothing to write", "tag_not_found", CodeTagNotFound},
	{"nothing to plot", "tag_not_found", CodeTagNotFound},
	{"no track points found", "track_invalid", CodeTrackInvalid},
	{"too far beyond track", "track_invalid", CodeTrackInvalid},
	{"too far before track", "track_invalid", CodeTrackInvalid},
	{"file is empty", "invalid_file", CodeInvalidFile},
	{"unknown file type", "invalid_file", CodeInvalidFile},
	{"file format error", "invalid_file", CodeInvalidFile},
	{"format error in file", "invalid_file", CodeInvalidFile},
	{"not a valid", "invalid_file", CodeInvalidFile},
	{"corrupted", "invalid_file", CodeInvalidFile},
	{"invalid png chunk size", "invalid_file", CodeInvalidFile},
	{"invalid atom size", "invalid_file", CodeInvalidFile},
	{"terminator found in meta", "invalid_file", CodeInvalidFile},
	{"error opening file", "permission_denied", CodePermissionDenied},
}

// matchMessage returns the typed error of one message, or nil when no rule matches.
func matchMessage(message, input string) error {
	lower := strings.ToLower(message)
	for _, rule := range messageRules {
		if strings.Contains(lower, rule.pattern) {
			return &Error{Code: rule.code, Reason: rule.reason, Value: input}
		}
	}
	return nil
}

// mapFailure maps the stderr of a call that exited with a failure. The error lines come
// first, because a warning can name another cause.
func mapFailure(input string, stderr []byte) error {
	for _, warnings := range []bool{false, true} {
		for line := range strings.Lines(string(stderr)) {
			if strings.HasPrefix(line, "Warning:") != warnings {
				continue
			}
			if err := matchMessage(line, input); err != nil {
				return err
			}
		}
	}
	return runtimeError(input)
}

func mapInput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodeFileNotFound, Reason: "file_not_found", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return usage("input", path)
}

func mapOutput(path string, err error, fallback error) error {
	var typed *Error
	var wrapped *WrapOutcomeError
	switch {
	case errors.As(err, &typed), errors.As(err, &wrapped):
		return err
	case errors.Is(err, fs.ErrExist):
		return &Error{Code: contract.ConfirmationRequired, Reason: "overwrite", Value: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{Code: CodeOutputConflict, Reason: "output_conflict", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return fallback
}
