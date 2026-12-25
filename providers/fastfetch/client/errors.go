// Package client wraps fastfetch behind typed facts, reports, lists, and errors.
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
	CodePathNotFound     contract.Code = "FASTFETCH_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "FASTFETCH_PERMISSION_DENIED"
	CodeModuleInvalid    contract.Code = "FASTFETCH_MODULE_INVALID"
	CodeConfigInvalid    contract.Code = "FASTFETCH_CONFIG_INVALID"
	CodeNetworkBlocked   contract.Code = "FASTFETCH_NETWORK_BLOCKED"
	CodeProgramBlocked   contract.Code = "FASTFETCH_PROGRAM_BLOCKED"
	CodeLogoInvalid      contract.Code = "FASTFETCH_LOGO_INVALID"
	CodeNothingDetected  contract.Code = "FASTFETCH_NOTHING_DETECTED"
	CodeOutputConflict   contract.Code = "FASTFETCH_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// fastfetch.error.<Reason> and fastfetch.hint.<Reason>. Value is the input that it refuses.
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

// stderrRules maps the start of a message of fastfetch 2.72.0, as
// sources/fastfetch-runs.txt shows it. The client gives fastfetch no other config
// than the one that the caller chose.
var stderrRules = []struct{ prefix, reason string }{
	{"JsonConfig Error", "config_refused"},
	{"Error: failed to parse JSON config file", "config_refused"},
}

// mapStderr maps a failed run. An unknown failure is RUNTIME.
func mapStderr(stderr []byte) error {
	first, _, _ := strings.Cut(strings.TrimSpace(strings.ToValidUTF8(string(stderr), "\uFFFD")), "\n")
	for _, rule := range stderrRules {
		if strings.HasPrefix(first, rule.prefix) {
			return &Error{Code: CodeConfigInvalid, Reason: rule.reason, Value: first}
		}
	}
	return runtimeError()
}

// inputError maps a path that the caller gave as an input.
func inputError(err error, path string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return Usage("not_a_file", path)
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
