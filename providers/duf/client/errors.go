// Package client wraps duf behind typed filesystems and errors.
package client

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "DUF_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "DUF_PERMISSION_DENIED"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// duf.error.<Reason> and duf.hint.<Reason>. Value is the input that it refuses.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

func runtimeError() error { return &Error{Code: contract.Runtime, Reason: "runtime"} }

// failureRules maps the message of a failed duf 0.9.1, which intake.toml
// records under "Exit codes and messages". The first match wins.
var failureRules = []struct {
	prefix, suffix string
	code           contract.Code
	reason         string
}{
	{"lstat ", ": no such file or directory", CodePathNotFound, "path_not_found"},
	{"lstat ", ": permission denied", CodePermissionDenied, "permission_denied"},
}

// mapFailure maps what duf prints on stdout when it refuses a path. An unknown
// failure is RUNTIME.
func mapFailure(stdout []byte) error {
	text := strings.TrimSpace(string(stdout))
	for _, rule := range failureRules {
		path, found := strings.CutPrefix(text, rule.prefix)
		if !found {
			continue
		}
		if path, found = strings.CutSuffix(path, rule.suffix); found {
			return &Error{Code: rule.code, Reason: rule.reason, Value: path}
		}
	}
	return runtimeError()
}
