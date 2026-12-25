package client

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "DUCKDB_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "DUCKDB_PERMISSION_DENIED"
	CodeDatabaseInvalid  contract.Code = "DUCKDB_DATABASE_INVALID"
	CodeDatabaseLocked   contract.Code = "DUCKDB_DATABASE_LOCKED"
	CodeSQLInvalid       contract.Code = "DUCKDB_SQL_INVALID"
	CodeSQLUnsafe        contract.Code = "DUCKDB_SQL_UNSAFE"
	CodeSQLWrites        contract.Code = "DUCKDB_SQL_WRITES"
	CodeExtensionMissing contract.Code = "DUCKDB_EXTENSION_MISSING"
	CodeImportInvalid    contract.Code = "DUCKDB_IMPORT_INVALID"
	CodeNotFound         contract.Code = "DUCKDB_NOT_FOUND"
	CodeNoResult         contract.Code = "DUCKDB_NO_RESULT"
	CodeDumpIncomplete   contract.Code = "DUCKDB_DUMP_INCOMPLETE"
	CodeOutputInUse      contract.Code = "DUCKDB_OUTPUT_IN_USE"
	CodeOutputConflict   contract.Code = "DUCKDB_OUTPUT_CONFLICT"
	CodeCSVSkipped       contract.Code = "DUCKDB_CSV_SKIPPED"
)

// WrapError carries an outcome that sdk/wrap decided, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the run of duckdb stopped" }

// OverwriteRequiredError reports a write that needs an authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "confirmation required: " + e.Path }

// CodeError is a refusal with an own code. Reason names its message and its hint in the catalog.
type CodeError struct {
	Code   contract.Code
	Reason string
	Detail string
}

func (e *CodeError) Error() string { return e.Reason + ": " + e.Detail }

// InvalidError reports a bad value of the caller. Hint names its hint in the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

var errShape = errors.New("duckdb gave an unexpected answer")

// shapeError keeps the line of stderr that no rule knows. It gives RUNTIME.
type shapeError struct{ line string }

func (e *shapeError) Error() string { return errShape.Error() + ": " + e.line }

func fail(code contract.Code, reason, detail string) error { return &CodeError{code, reason, detail} }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

const importHead = "Failed To Import Error: "

var errorLine = regexp.MustCompile(`(?m)^[A-Z][A-Za-z -]* Error: | cannot be used in -safe mode$`)

// rules maps the first line of stderr, in order. Each pattern comes from the runs in sources.
// A message starts with the kind of its error, so text of the caller inside a message never selects a rule for a file.
var rules = []struct {
	pattern *regexp.Regexp
	code    contract.Code
	reason  string
}{
	{regexp.MustCompile(`^IO Error: The file ".*" exists, but it is not a valid DuckDB database file!$`), CodeDatabaseInvalid, "database_invalid"},
	{regexp.MustCompile(`^IO Error: Could not read enough bytes from file `), CodeDatabaseInvalid, "database_invalid"},
	{regexp.MustCompile(`^Data Corruption Error: `), CodeDatabaseInvalid, "database_invalid"},
	{regexp.MustCompile(`^IO Error: Could not set lock on file `), CodeDatabaseLocked, "database_locked"},
	{regexp.MustCompile(`^Invalid Input Error: Cannot execute statement of type ".*" on database ".*" which is attached in read-only mode!$`), CodeSQLWrites, "sql_writes"},
	{regexp.MustCompile(`^Permission Error: `), CodeSQLUnsafe, "sql_unsafe"},
	{regexp.MustCompile(`^Invalid Input Error: Cannot change configuration option `), CodeSQLUnsafe, "sql_unsafe"},
	{regexp.MustCompile(`^\.[a-z_./]+ cannot be used in -safe mode$`), CodeSQLUnsafe, "sql_unsafe"},
	{regexp.MustCompile(`^Catalog Error: .* is not in the catalog, but it exists in the .* extension\.$`), CodeExtensionMissing, "extension_missing"},
	{regexp.MustCompile(`^TransactionContext Error: `), CodeSQLInvalid, "transaction"},
	{regexp.MustCompile(`^(?:Parser|Binder|Catalog|Conversion|Constraint|Invalid|Invalid Input|Out of Range|Dependency|Sequence|Not implemented) Error: `), CodeSQLInvalid, "sql_invalid"},
}

func failed(stderr string) bool { return errorLine.MatchString(stderr) }

// mapStderr reads the first line of stderr. An error of the file names the input, and an error of the SQL keeps its text.
func mapStderr(input, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	loads := strings.HasPrefix(stderr, importHead)
	if loads {
		_, stderr, _ = strings.Cut(stderr, "\n")
	}
	line, rest, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if strings.Contains(line, " CSV Error on Line: ") {
		// The first line gives only the place. The reason follows the line of the file.
		_, rest, _ = strings.Cut(rest, "\n")
		reason, _, _ := strings.Cut(rest, "\n")
		line += ". " + strings.TrimSuffix(reason, ".")
	}
	for _, rule := range rules {
		if !rule.pattern.MatchString(line) {
			continue
		}
		switch {
		case loads && (rule.code == CodeSQLInvalid || rule.code == CodeDatabaseInvalid):
			return fail(CodeImportInvalid, "import_invalid", line)
		case rule.code == CodeDatabaseInvalid && namesOther(line, input):
			return fail(CodeSQLInvalid, "sql_invalid", line)
		case rule.code == CodeDatabaseInvalid || rule.code == CodeDatabaseLocked:
			return fail(rule.code, rule.reason, input)
		}
		return fail(rule.code, rule.reason, line)
	}
	return &shapeError{line}
}

var namedFile = regexp.MustCompile(` file ['"](.+?)['"]`)

// namesOther reports that a message about damage names a data file, not the database.
func namesOther(line, input string) bool {
	found := namedFile.FindStringSubmatch(line)
	return input == Memory || found != nil && filepath.Base(found[1]) != filepath.Base(input)
}

// ownFailure hides a SQL error behind RUNTIME when the caller gave no SQL.
func ownFailure(err error) error {
	var e *CodeError
	if errors.As(err, &e) && e.Code == CodeSQLInvalid {
		return &shapeError{e.Detail}
	}
	return err
}
