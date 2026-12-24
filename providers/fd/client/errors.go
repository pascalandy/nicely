// Package client wraps fd behind typed searches, results, and errors.
package client

import (
	"bytes"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "FD_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "FD_PERMISSION_DENIED"
	CodeInvalidPattern   contract.Code = "FD_INVALID_PATTERN"
	CodeCommandNotFound  contract.Code = "FD_COMMAND_NOT_FOUND"
	CodeTooManyMatches   contract.Code = "FD_TOO_MANY_MATCHES"
	CodeNameNotUTF8      contract.Code = "FD_NAME_NOT_UTF8"
	CodeCommandFailed    contract.Code = "FD_COMMAND_FAILED"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// fd.error.<Reason> and fd.hint.<Reason>. Value is the input that it refuses.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

func runtimeError() error { return &Error{Code: contract.Runtime, Reason: "runtime"} }

func usage(reason, value string) error {
	return &Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

// stderrRules maps the stderr of fd 10.5.2, which intake.toml records under
// "Exit codes and stderr" and "Command templates". The first match wins.
var stderrRules = []struct {
	pattern string
	code    contract.Code
	reason  string
}{
	{"regex parse error", CodeInvalidPattern, "pattern"},
	{"error parsing glob", CodeInvalidPattern, "pattern"},
	{"compiled regex exceeds size limit", CodeInvalidPattern, "pattern"},
	{"contains a path-separation character", CodeInvalidPattern, "separator"},
	{"is not a valid date or duration", contract.UsageInvalid, "time"},
	{"for '--size <size>'", contract.UsageInvalid, "size"},
	{"only one placeholder allowed", contract.UsageInvalid, "template"},
	{"must be a fixed executable", contract.UsageInvalid, "template"},
	{"is not a directory", CodePathNotFound, "path_not_found"},
}

// mapStderr maps a failed search. An unknown failure is RUNTIME.
func mapStderr(stderr []byte) error {
	text := strings.ToLower(string(stderr))
	for _, rule := range stderrRules {
		if strings.Contains(text, rule.pattern) {
			return &Error{Code: rule.code, Reason: rule.reason}
		}
	}
	return runtimeError()
}

const (
	errorPrefix = "[fd error]: "
	maxSamples  = 20
)

// walkErrors reads the folders that fd could not search. It reports false
// when stderr holds anything else, so a new kind of message is never hidden.
func walkErrors(stderr []byte) (count int, samples []string, known bool) {
	known = true
	for line := range bytes.Lines(stderr) {
		text := strings.TrimSpace(strings.ToValidUTF8(string(line), "\uFFFD"))
		if text == "" {
			continue
		}
		message, found := strings.CutPrefix(text, errorPrefix)
		if !found {
			known = false
			continue
		}
		count++
		if len(samples) < maxSamples {
			samples = append(samples, message)
		}
	}
	return count, samples, known
}
