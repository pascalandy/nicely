package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The codes of this provider.
const (
	CodeFileNotFound     contract.Code = "QSV_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "QSV_PERMISSION_DENIED"
	CodeInvalidInput     contract.Code = "QSV_INVALID_INPUT"
	CodeInvalidRequest   contract.Code = "QSV_INVALID_REQUEST"
	CodeScriptFailed     contract.Code = "QSV_SCRIPT_FAILED"
	CodeNetworkRefused   contract.Code = "QSV_NETWORK_REFUSED"
	CodeNotCached        contract.Code = "QSV_NOT_CACHED"
	CodeEmptyOutput      contract.Code = "QSV_EMPTY_OUTPUT"
	CodeOutputConflict   contract.Code = "QSV_OUTPUT_CONFLICT"
	CodeNote             contract.Code = "QSV_NOTE"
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

// InvalidInputError reports a file that qsv cannot read whole.
type InvalidInputError struct{ Detail string }

func (e *InvalidInputError) Error() string { return "invalid input: " + e.Detail }

// InvalidRequestError reports a column, a query, or an option that qsv refuses.
type InvalidRequestError struct{ Detail string }

func (e *InvalidRequestError) Error() string { return "invalid request: " + e.Detail }

// ScriptFailedError reports a Luau script or a program that failed on a row.
type ScriptFailedError struct{ Detail string }

func (e *ScriptFailedError) Error() string { return "script failed: " + e.Detail }

// NetworkRefusedError reports a call that needs a remote file, which this provider never fetches.
type NetworkRefusedError struct{ Detail string }

func (e *NetworkRefusedError) Error() string { return "network refused: " + e.Detail }

// NotCachedError reports a name that the qsv cache does not hold.
type NotCachedError struct{ Name string }

func (e *NotCachedError) Error() string { return "not cached: " + e.Name }

// EmptyOutputError reports a result without a byte, which platform.FileOutput does not publish.
type EmptyOutputError struct{}

func (e *EmptyOutputError) Error() string { return "empty result" }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// DeleteRequiredError reports a deletion without authorization.
type DeleteRequiredError struct{ Count int }

func (e *DeleteRequiredError) Error() string { return "deletion needs a confirmation" }

// OutputConflictError reports an authorized destination that changed during the run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return "output conflict: " + e.Path }

// UsageError reports an invalid argument before any run. Hint names a catalog hint.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected end or output of qsv.
type RuntimeError struct{ Detail string }

func (e *RuntimeError) Error() string { return "qsv runtime error: " + e.Detail }

type maker func(detail string) error

func badInput(d string) error   { return &InvalidInputError{Detail: d} }
func badRequest(d string) error { return &InvalidRequestError{Detail: d} }
func badScript(d string) error  { return &ScriptFailedError{Detail: d} }
func notCached(d string) error  { return &NotCachedError{Name: d} }
func noNetwork(d string) error  { return &NetworkRefusedError{Detail: d} }

// stderrRules maps the ends of qsv 30.0.0 that sources/qsv-failures.txt records.
// A rule needs both its exit and its text, and the first match wins. An empty text matches any stderr.
var stderrRules = []struct {
	exit int
	text string
	make maker
}{
	{3, "network error", noNetwork},
	{1, "error sending request", noNetwork},
	{1, "Retrieval is disabled", noNetwork},
	{1, "ConnectionRefused", noNetwork},
	{1, "Zip error", badInput},
	{1, "failed to fill whole buffer", badInput},
	{1, "InvalidFooter", badInput},
	{1, "File out of specification", badInput},
	{1, "kind: InvalidInput", badInput},
	{1, "Failed to convert special format", badInput},
	{1, "unsupported file format", badInput},
	{1, "Cannot compile JSONschema", badInput},
	{2, "not supported. The excel command", badInput},
	{2, "", badRequest},
	{1, "Luau errors encountered", badScript},
	{1, "child commands exited", badScript},
	{1, "does not exist as a named header", badRequest},
	{1, "Regex error", badRequest},
	{1, "io error: No such file", badRequest},
	{1, "no cached entry", notCached},
	{1, "invalid --older-than value", badRequest},
	{1, "is out of bounds", badRequest},
	{1, "syntax error:", badRequest},
	{1, "Cannot retrieve range", badRequest},
	{1, "Please specify a geometry", badRequest},
	{1, "No numeric values found", badRequest},
	{1, "No plottable rows found", badRequest},
	{1, "No mappable rows found", badRequest},
	{1, "No flows found", badRequest},
	{1, "No complete rows found", badRequest},
	{1, "skipped for unusable geometry", badRequest},
	{1, "Invalid column selected", badRequest},
	{1, "named range not found", badRequest},
	{1, "Shapefile component", badInput},
	{1, "join keys did not fulfill", badInput},
	{1, "Failed to execute query", badRequest},
	{1, "Polars error", badRequest},
	{1, "Conversion error", badInput},
	{1, "Failed to parse JSON", badInput},
	{1, "Could not parse input line", badInput},
	{1, "corrupt input", badInput},
	{1, "Invalid checksum line", badInput},
	{1, "csv error:", badInput},
	{1, "CSV error:", badInput},
}

// warningRules maps the lines of a failure that qsv 30.0.0 reports with exit 0.
var warningRules = []struct {
	text string
	make maker
}{
	{"input passed through unchanged", badRequest},
	{"failed to render", badRequest},
}

func mapWarning(line string) error {
	for _, rule := range warningRules {
		if strings.Contains(line, rule.text) {
			return rule.make(strings.TrimSpace(line))
		}
	}
	return nil
}

// notSnappy reports the verdict of qsv snappy check on a file of another format, or on a cut one.
func notSnappy(stderr string) bool { return strings.Contains(stderr, "snappy file") }

func mapFailure(exit int, stderr string) error {
	for _, rule := range stderrRules {
		if exit == rule.exit && strings.Contains(stderr, rule.text) {
			return rule.make(detail(stderr, rule.text))
		}
	}
	return &RuntimeError{Detail: fmt.Sprintf("exit %d: %s", exit, detail(stderr, ""))}
}

// detail returns the line that starts with ERROR:, else the one that holds text, else the first line.
func detail(stderr, text string) string {
	first := ""
	if _, after, found := strings.Cut(stderr, "\nERROR: "); found {
		return strings.TrimSpace(strings.SplitN(after, "\n", 2)[0])
	}
	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if first == "" {
			first = line
		}
		if text != "" && strings.Contains(line, text) {
			return line
		}
	}
	return first
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &FileNotFoundError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	}
	return &UsageError{Hint: "input", Detail: path}
}

// outputError maps a refusal of platform.FileOutput. A nil error stays nil.
func outputError(path string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	}
	return &UsageError{Hint: "output", Detail: path}
}
