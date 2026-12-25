// Package client wraps dust behind typed measures, results, and errors.
package client

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "DUST_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "DUST_PERMISSION_DENIED"
	CodeInvalidPattern   contract.Code = "DUST_INVALID_PATTERN"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// dust.error.<Reason> and dust.hint.<Reason>. Value is the input that it refuses.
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

// stderrRules maps the first stderr line of dust 1.2.8, which intake.toml
// records under "Exit codes and stderr". A path can follow each text, so only
// the start of the line counts.
var stderrRules = []struct {
	prefix string
	code   contract.Code
	reason string
}{
	{"Ignoring bad value for regex", CodeInvalidPattern, "pattern"},
	{"Ignoring invalid min-size: ", contract.UsageInvalid, "size"},
	{"Invalid value for time filter: ", contract.UsageInvalid, "days"},
	{"No such file or directory: ", CodePathNotFound, "path_vanished"},
}

// mapStderr maps a failed measure. An unknown failure is RUNTIME.
func mapStderr(stderr []byte) error {
	text := strings.TrimSpace(string(stderr))
	for _, rule := range stderrRules {
		if strings.HasPrefix(text, rule.prefix) {
			return &Error{Code: rule.code, Reason: rule.reason}
		}
	}
	return runtimeError()
}

// scanPrefixes start the messages that dust prints when it exits 0 with an
// incomplete total.
var scanPrefixes = []string{
	"No such file or directory: ",
	"Did not have permissions for ",
	"Too many Interrupted Errors occurred while scanning filesystem",
}

const (
	maxProblems     = 20
	maxProblemRunes = 1000
)

// scanProblems reads what dust could not measure. It reports false when stderr
// starts with anything else, so a new kind of message is never hidden. A line
// without a known start continues the one before it, because a name can hold a
// newline.
func scanProblems(stderr []byte) (problems []string, known bool) {
	problems = []string{}
	for line := range strings.Lines(strings.ToValidUTF8(string(stderr), "\uFFFD")) {
		line = strings.TrimRight(line, "\n")
		if !startsScanProblem(line) {
			if len(problems) == 0 && strings.TrimSpace(line) != "" {
				return problems, false
			}
			continue
		}
		if len(problems) < maxProblems {
			problems = append(problems, clip(line))
		}
	}
	return problems, true
}

func startsScanProblem(line string) bool {
	for _, prefix := range scanPrefixes {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

func clip(line string) string {
	if runes := []rune(line); len(runes) > maxProblemRunes {
		return string(runes[:maxProblemRunes]) + "…"
	}
	return line
}
