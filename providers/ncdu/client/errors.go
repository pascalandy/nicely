// Package client wraps ncdu behind typed exports, totals, and errors.
package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "NCDU_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "NCDU_PERMISSION_DENIED"
	CodeInvalidExport    contract.Code = "NCDU_INVALID_EXPORT"
	CodeOutputConflict   contract.Code = "NCDU_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// ncdu.error.<Reason> and ncdu.hint.<Reason>. Value is the input that it refuses.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

func runtimeError() error { return &Error{Code: contract.Runtime, Reason: "runtime"} }

// Usage refuses an input of the caller.
func Usage(reason, value string) error {
	return &Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

// clearScreen starts each message of ncdu on stderr.
const clearScreen = "\x1b[J"

// stderrRules maps the start of the message of ncdu 2.9.2, as
// sources/ncdu-runs.txt shows it.
var stderrRules = []struct {
	prefix string
	code   contract.Code
	reason string
}{
	{"Error opening directory: No such file or directory", CodePathNotFound, "path_not_found"},
	{"Error opening directory: Access denied", CodePermissionDenied, "permission_denied"},
	{"Error importing file on line ", CodeInvalidExport, "invalid_export"},
	{"Error reading file ", CodeInvalidExport, "invalid_export"},
	{"Error reading excludes from ", contract.UsageInvalid, "bad_patterns"},
}

// mapStderr maps a failed run on the input value. An unknown failure is RUNTIME.
func mapStderr(stderr []byte, value string) error {
	text := strings.TrimPrefix(strings.TrimSpace(string(stderr)), clearScreen)
	for _, rule := range stderrRules {
		if strings.HasPrefix(text, rule.prefix) {
			return &Error{Code: rule.code, Reason: rule.reason, Value: value}
		}
	}
	return runtimeError()
}

// ownFault keeps a signal. It turns a refusal of our own export into RUNTIME,
// because no input of the caller caused it.
func ownFault(err error) error {
	var wrapped *WrapOutcomeError
	if errors.As(err, &wrapped) {
		return err
	}
	return runtimeError()
}

// inputError maps a path that the caller gave as an input.
func inputError(err error, path, otherwise string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return Usage(otherwise, path)
}

// outputError maps a failure of the output path, before or during publication.
func outputError(err error, path string) error {
	var typed *Error
	var wrapped *WrapOutcomeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typed), errors.As(err, &wrapped):
		return err
	case errors.Is(err, fs.ErrExist):
		return &Error{Code: contract.ConfirmationRequired, Value: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{Code: CodeOutputConflict, Reason: "output_conflict", Value: path}
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "output_parent", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "output_permission", Value: path}
	case errors.Is(err, fs.ErrInvalid):
		return Usage("bad_output", path)
	}
	return runtimeError()
}
