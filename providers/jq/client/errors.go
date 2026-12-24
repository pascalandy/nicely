package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound     contract.Code = "JQ_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "JQ_PERMISSION_DENIED"
	CodeInvalidInput     contract.Code = "JQ_INVALID_INPUT"
	CodeInvalidFilter    contract.Code = "JQ_INVALID_FILTER"
	CodeFilterFailed     contract.Code = "JQ_FILTER_FAILED"
	CodeEmptyOutput      contract.Code = "JQ_EMPTY_OUTPUT"
	CodeOutputConflict   contract.Code = "JQ_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries an outcome that the SDK built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// FileNotFoundError reports a missing file that the call names.
type FileNotFoundError struct{ Path string }

func (e *FileNotFoundError) Error() string { return "missing file: " + e.Path }

// PermissionDeniedError reports a path that the user cannot read or write.
type PermissionDeniedError struct{ Path string }

func (e *PermissionDeniedError) Error() string { return "permission denied: " + e.Path }

// InvalidInputError reports a file whose content the command cannot read whole.
type InvalidInputError struct{ Path, Detail string }

func (e *InvalidInputError) Error() string { return "invalid input: " + e.Path + ": " + e.Detail }

// InvalidFilterError reports a filter that jq cannot compile.
type InvalidFilterError struct{ Detail string }

func (e *InvalidFilterError) Error() string { return "invalid filter: " + e.Detail }

// FilterFailedError reports a filter that stopped on the data.
type FilterFailedError struct{ Detail string }

func (e *FilterFailedError) Error() string { return "filter failed: " + e.Detail }

// EmptyOutputError reports a filter without output, which platform.FileOutput does not publish.
type EmptyOutputError struct{}

func (e *EmptyOutputError) Error() string { return "the filter gave no output" }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// OutputConflictError reports an authorized destination that changed during the run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return "output conflict: " + e.Path }

// UsageError reports an invalid argument before any run. Hint names a catalog hint.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected end or output of jq.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "jq runtime error"
	}
	return e.Err.Error()
}

// stderrRules maps the ends of jq 1.8.2 that sources/jq-experiments.txt and sources/jq-halt-error.txt record.
// A rule needs both its exit and its text. An empty text matches any stderr.
// Exit 0 with its text marks a record that --seq dropped, as the run of cut.seq shows.
var stderrRules = []struct {
	exit  int
	text  string
	build func(path, detail string) error
}{
	{0, "ignoring parse error", func(p, d string) error { return &InvalidInputError{Path: p, Detail: d} }},
	{3, "compile error", func(_, d string) error { return &InvalidFilterError{Detail: d} }},
	{5, "jq: parse error:", func(p, d string) error { return &InvalidInputError{Path: p, Detail: d} }},
	{2, "Bad JSON in --slurpfile", func(p, d string) error { return &InvalidInputError{Path: p, Detail: d} }},
	{5, "", func(_, d string) error { return &FilterFailedError{Detail: d} }},
}

func mapFailure(path string, exit int, stderr []byte) error {
	text := string(stderr)
	for _, rule := range stderrRules {
		if exit == rule.exit && strings.Contains(text, rule.text) {
			return rule.build(path, detail(text))
		}
	}
	if exit == 0 {
		return nil
	}
	return &RuntimeError{Err: fmt.Errorf("unexpected exit %d", exit)}
}

// detail returns the first line of a jq diagnostic without its fixed prefix.
func detail(stderr string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	line = strings.TrimPrefix(line, "jq: ")
	return strings.TrimPrefix(line, "error: ")
}
