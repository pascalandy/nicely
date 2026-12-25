package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound      contract.Code = "YQ_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "YQ_PERMISSION_DENIED"
	CodeInvalidInput      contract.Code = "YQ_INVALID_INPUT"
	CodeInvalidExpression contract.Code = "YQ_INVALID_EXPRESSION"
	CodeExpressionFailed  contract.Code = "YQ_EXPRESSION_FAILED"
	CodeUnsupportedOutput contract.Code = "YQ_UNSUPPORTED_OUTPUT"
	CodeEmptyOutput       contract.Code = "YQ_EMPTY_OUTPUT"
	CodeOutputConflict    contract.Code = "YQ_OUTPUT_CONFLICT"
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

// InvalidExpressionError reports an expression that yq cannot parse, or an operator that the client blocks.
type InvalidExpressionError struct{ Detail string }

func (e *InvalidExpressionError) Error() string { return "invalid expression: " + e.Detail }

// ExpressionFailedError reports an expression that stopped on the data.
type ExpressionFailedError struct{ Detail string }

func (e *ExpressionFailedError) Error() string { return "expression failed: " + e.Detail }

// UnsupportedOutputError reports a result that the output format cannot hold.
type UnsupportedOutputError struct{ Detail string }

func (e *UnsupportedOutputError) Error() string { return "unsupported output: " + e.Detail }

// EmptyOutputError reports an expression without a result to write.
type EmptyOutputError struct{}

func (e *EmptyOutputError) Error() string { return "the expression gave no result" }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// OutputConflictError reports an authorized destination that changed during the run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return "output conflict: " + e.Path }

// UsageError reports an invalid argument before any run. Hint names a catalog hint.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected end or output of yq.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "yq runtime error: " + e.Err.Error() }

func drift(format string, args ...any) error { return &RuntimeError{Err: fmt.Errorf(format, args...)} }

func badFile(path, detail string) error { return &InvalidInputError{Path: path, Detail: detail} }
func badSyntax(_, detail string) error  { return &InvalidExpressionError{Detail: detail} }
func badOutput(_, detail string) error  { return &UnsupportedOutputError{Detail: detail} }
func badRun(_, detail string) error     { return &ExpressionFailedError{Detail: detail} }

// NoMatchError reports that -e found no true result.
type NoMatchError struct{}

func (e *NoMatchError) Error() string { return "no result is true" }

// noMatch is the stderr of -e when no result is true (sources/yq-experiments.txt, "exit status").
const noMatch = "Error: no matches found"

// stderrRules maps the failures of yq 4.54.1, which all exit 1 (sources/yq-experiments.txt).
// The first match wins, and the last row takes each other message of an expression.
var stderrRules = []struct {
	text  string
	build func(path, detail string) error
}{
	{noMatch, func(_, _ string) error { return &NoMatchError{} }},
	{"Error: bad file '", badFile},
	{"Error: hcl parse error", badFile},
	{"Error: bad expression", badSyntax},
	{"lexer: invalid input text", badSyntax},
	{" args but there is ", badSyntax},
	{" arg but received none", badSyntax},
	{"operations have been disabled", badSyntax},
	{"operations are disabled", badSyntax},
	{"encoding only works for arrays", badOutput},
	{"Error: cannot encode ", badOutput},
	{"expects a mapping at the root level", badOutput},
	{"INI encoder supports only", badOutput},
	{"encoder NYI", badOutput},
	{"error calling MarshalJSON", badOutput},
	{"Error: ", badRun},
}

// mapFailure turns a failed run into a typed error. The first input names a file that yq does not name.
func mapFailure(inputs []string, exit int, stderr []byte) error {
	text := string(stderr)
	if exit == 1 {
		for _, rule := range stderrRules {
			if strings.Contains(text, rule.text) {
				return rule.build(blamed(inputs, text), detail(text))
			}
		}
	}
	return drift("unexpected exit %d", exit)
}

func blamed(inputs []string, text string) string {
	for _, path := range inputs {
		if strings.Contains(text, "bad file '"+fileArg(path)+"'") {
			return path
		}
	}
	return first(inputs)
}

// detail returns the last clause of the first diagnostic line, without the path that the message already names.
func detail(stderr string) string {
	_, line, _ := strings.Cut(stderr, "Error: ")
	line, _, _ = strings.Cut(strings.TrimSpace(line), "\n")
	if strings.HasPrefix(line, "bad file '") {
		if _, rest, found := strings.Cut(line, "': "); found {
			line = rest
		}
	}
	const marshal = "error calling MarshalJSON for type *yqlib.CandidateNode: "
	if i := strings.LastIndex(line, marshal); i >= 0 {
		line = line[i+len(marshal):]
	}
	return strings.TrimRight(line, ". ")
}
