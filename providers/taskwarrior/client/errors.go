package client

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider.
const (
	CodeConfigNotFound    contract.Code = "TASKWARRIOR_CONFIG_NOT_FOUND"
	CodeDataNotFound      contract.Code = "TASKWARRIOR_DATA_NOT_FOUND"
	CodeDataInvalid       contract.Code = "TASKWARRIOR_DATA_INVALID"
	CodeDataLocked        contract.Code = "TASKWARRIOR_DATA_LOCKED"
	CodePermissionDenied  contract.Code = "TASKWARRIOR_PERMISSION_DENIED"
	CodeFileNotFound      contract.Code = "TASKWARRIOR_FILE_NOT_FOUND"
	CodeNoMatch           contract.Code = "TASKWARRIOR_NO_MATCH"
	CodeExpressionInvalid contract.Code = "TASKWARRIOR_EXPRESSION_INVALID"
	CodeValueInvalid      contract.Code = "TASKWARRIOR_VALUE_INVALID"
	CodeStateConflict     contract.Code = "TASKWARRIOR_STATE_CONFLICT"
	CodeNothingToUndo     contract.Code = "TASKWARRIOR_NOTHING_TO_UNDO"
	CodeImportInvalid     contract.Code = "TASKWARRIOR_IMPORT_INVALID"
	CodeSyncNotConfigured contract.Code = "TASKWARRIOR_SYNC_NOT_CONFIGURED"
	CodeSyncNeedsServer   contract.Code = "TASKWARRIOR_SYNC_NEEDS_SERVER"
	CodeSyncFailed        contract.Code = "TASKWARRIOR_SYNC_FAILED"
)

// WrapError carries an outcome that sdk/wrap decided, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the run of task stopped" }

// ConsentError reports a write that needs an authorization. Reason names its text in the catalog.
type ConsentError struct {
	Reason, Detail string
	Count          int
}

func (e *ConsentError) Error() string { return "confirmation required: " + e.Reason }

// CodeError is a refusal with a code. Reason names its message and its hint in the catalog.
type CodeError struct {
	Code   contract.Code
	Reason string
	Detail string
}

func (e *CodeError) Error() string { return e.Reason + ": " + e.Detail }

// InvalidError reports a bad value of the caller. Hint names its hint in the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

var (
	errShape = errors.New("task gave an unexpected answer")
	// errEmpty is the silent exit 1 of a report without a row.
	errEmpty = errors.New("no row")
)

// failureError keeps the exit and the text that no rule knows. It gives RUNTIME.
type failureError struct {
	exit int
	text string
}

func (e *failureError) Error() string { return fmt.Sprintf("task: exit %d: %s", e.exit, e.text) }

func fail(code contract.Code, reason, detail string) error { return &CodeError{code, reason, detail} }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// patterns map one whole line of sources/task-refusal-runs.txt. A line can quote text of the caller, so each pattern is anchored.
var patterns = []struct {
	line   *regexp.Regexp
	code   contract.Code
	reason string
}{
	{regexp.MustCompile(`^Cannot proceed without rc file\.$`), CodeConfigNotFound, "config_not_found"},
	{regexp.MustCompile(`^unable to open database file: .*Error code 14: `), CodeDataNotFound, "data_not_found"},
	{regexp.MustCompile(`: Error code (?:26|11): (?:file is not a database|database disk image is malformed)$`), CodeDataInvalid, "data_invalid"},
	{regexp.MustCompile(`: Error code [0-9]+: database is locked$`), CodeDataLocked, "data_locked"},
	{regexp.MustCompile(`: Error code [0-9]+: attempt to write a readonly database$`), CodePermissionDenied, "permission_denied"},
	{regexp.MustCompile(`^The expression could not be evaluated\.$`), CodeExpressionInvalid, "expression_invalid"},
	{regexp.MustCompile(`^Mismatched parentheses in expression$`), CodeExpressionInvalid, "expression_invalid"},
	{regexp.MustCompile(`^No expression to evaluate\.$`), CodeExpressionInvalid, "expression_invalid"},
	{regexp.MustCompile(`^Cannot divide by zero$`), CodeExpressionInvalid, "expression_invalid"},
	{regexp.MustCompile(`^'.*' is not a DOM reference\.$`), CodeExpressionInvalid, "reference_invalid"},
	{regexp.MustCompile(`^'.*' is not a valid date in the '.*' format\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^The '.*' attribute does not allow a value of '.*'\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^The value '.*' is not a valid numeric value\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^The duration value '.*' is not supported\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^The status '.*' is not valid\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^Cannot add a task that is blank\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^A recurring task must also have a 'due' date\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^Virtual tags \(including '.*'\) are reserved and may not be added or removed\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^Could not create a dependency on task .* - not found\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^Not a valid UUID '.*'\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^The color '.*' is not recognized\.$`), CodeValueInvalid, "value_invalid"},
	{regexp.MustCompile(`^Task .* already started\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^Task .* not started\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^Task .* is neither pending nor waiting\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^Task .* is not deletable\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^Task .* must be deleted before it can be purged\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^The specified task has no annotations that can be deleted\.$`), CodeStateConflict, "state_conflict"},
	{regexp.MustCompile(`^Record not recognized as format 4\. in .* at line [0-9]+$`), CodeImportInvalid, "import_invalid"},
	{regexp.MustCompile(`^sync\.[a-z_.]+ is required$`), CodeSyncNotConfigured, "sync_not_configured"},
	{regexp.MustCompile(`^No sync\.\* settings are configured\. See task-sync\(5\)\.$`), CodeSyncNotConfigured, "sync_not_configured"},
	{regexp.MustCompile(`^Server Error: git .* failed$`), CodeSyncFailed, "sync_failed"},
}

// mapFailure maps the lines that task printed. An unknown text gives RUNTIME.
func mapFailure(exit int, text string) error {
	text = strings.TrimSpace(ansi.ReplaceAllString(text, ""))
	if exit == 1 && (text == "" || text == "No projects." || text == "No matches." || text == "No tags.") {
		return errEmpty
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		for _, p := range patterns {
			if p.line.MatchString(line) {
				return fail(p.code, p.reason, line)
			}
		}
	}
	return &failureError{exit, text}
}

// checkFile accepts an existing regular file that this user can read.
func checkFile(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, "file_not_found", path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	return invalid("file", "%s", err)
}
