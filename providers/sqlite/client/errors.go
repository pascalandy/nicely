package client

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "SQLITE_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "SQLITE_PERMISSION_DENIED"
	CodeDatabaseInvalid  contract.Code = "SQLITE_DATABASE_INVALID"
	CodeDatabaseLocked   contract.Code = "SQLITE_DATABASE_LOCKED"
	CodeIntegrityFailed  contract.Code = "SQLITE_INTEGRITY_FAILED"
	CodeSQLInvalid       contract.Code = "SQLITE_SQL_INVALID"
	CodeSQLUnsafe        contract.Code = "SQLITE_SQL_UNSAFE"
	CodeSQLWrites        contract.Code = "SQLITE_SQL_WRITES"
	CodeImportInvalid    contract.Code = "SQLITE_IMPORT_INVALID"
	CodeNotArchive       contract.Code = "SQLITE_NOT_ARCHIVE"
	CodeNotFound         contract.Code = "SQLITE_NOT_FOUND"
	CodeNoResult         contract.Code = "SQLITE_NO_RESULT"
	CodeCopyIncomplete   contract.Code = "SQLITE_COPY_INCOMPLETE"
	CodeOutputConflict   contract.Code = "SQLITE_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that sdk/wrap decided, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the run of sqlite3 stopped" }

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

var errShape = errors.New("sqlite3 gave an unexpected answer")

// shapeError keeps the line of stderr that no rule knows. It gives RUNTIME.
type shapeError struct{ line string }

func (e *shapeError) Error() string { return errShape.Error() + ": " + e.line }

func fail(code contract.Code, reason, detail string) error { return &CodeError{code, reason, detail} }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// scriptName is the private copy of a script, which sqlite3 names in its messages.
const scriptName = "ncly-script.sql"

var (
	scriptLine = regexp.MustCompile(`^(?:Parse e|Runtime e|E)rror near line (\d+) of .*?` + regexp.QuoteMeta(scriptName) + `: `)
	position   = regexp.MustCompile(`^(?:(?:Parse |Runtime )?[Ee]rror(?: in \d+[a-z]{2} command line argument)?|argv\[\d+\]|line \d+|<cmdline>:\d+|sql error): (?:in prepare, |\(\d+\) )?`)
	number     = regexp.MustCompile(` \(\d+\)$`)
	unsafe     = regexp.MustCompile(`^cannot (?:run|use) .* in safe mode$`)
	importLine = regexp.MustCompile(`^.*?:(\d+): (expected \d+ columns .*|INSERT failed: .*)$`)
)

// exact maps whole messages of sources/sqlite3-runs.txt. A message can quote SQL, so a part of a message proves nothing.
var exact = map[string]struct {
	code   contract.Code
	reason string
}{
	"file is not a database":                          {CodeDatabaseInvalid, "database_invalid"},
	"database disk image is malformed":                {CodeDatabaseInvalid, "database_invalid"},
	"database is locked":                              {CodeDatabaseLocked, "database_locked"},
	"attempt to write a readonly database":            {CodeSQLWrites, "sql_writes"},
	"database does not contain an 'sqlar' table":      {CodeNotArchive, "not_archive"},
	"no such table: sqlar":                            {CodeNotArchive, "not_archive"},
	"cannot start a transaction within a transaction": {CodeSQLInvalid, "transaction"},
	"cannot commit - no transaction is active":        {CodeSQLInvalid, "transaction"},
}

// mapStderr reads the first line of stderr. A SQL error keeps its text, and anything else gives a shapeError, so RUNTIME.
func mapStderr(input, stderr string) error {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	where, known := "", false
	if m := scriptLine.FindStringSubmatch(line); m != nil {
		n, _ := strconv.Atoi(m[1])
		line, where, known = line[len(m[0]):], fmt.Sprintf("line %d: ", n-scriptOffset), true
	} else if m := position.FindString(line); m != "" {
		line, known = line[len(m):], true
	}
	if !known && !unsafe.MatchString(line) && exact[line].code == "" {
		return &shapeError{line}
	}
	message := number.ReplaceAllString(line, "")
	if unsafe.MatchString(message) {
		return fail(CodeSQLUnsafe, "sql_unsafe", where+message)
	}
	if e := exact[message]; e.code != "" {
		detail := input
		if e.code == CodeSQLInvalid || detail == "" {
			detail = where + message
		}
		return fail(e.code, e.reason, detail)
	}
	return fail(CodeSQLInvalid, "sql_invalid", where+message)
}

// ownFailure hides a SQL error behind RUNTIME when the caller gave no SQL.
func ownFailure(err error) error {
	var e *CodeError
	if errors.As(err, &e) && e.Code == CodeSQLInvalid {
		return &shapeError{e.Detail}
	}
	return err
}
