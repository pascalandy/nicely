package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The own codes of the provider, as the manifest declares them.
const (
	CodeFileNotFound     contract.Code = "OUCH_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "OUCH_PERMISSION_DENIED"
	CodeInvalidArchive   contract.Code = "OUCH_INVALID_ARCHIVE"
	CodeUnsafeArchive    contract.Code = "OUCH_UNSAFE_ARCHIVE"
	CodeUnknownFormat    contract.Code = "OUCH_UNKNOWN_FORMAT"
	CodeNotListable      contract.Code = "OUCH_NOT_LISTABLE"
	CodeUnsupportedInput contract.Code = "OUCH_UNSUPPORTED_INPUT"
	CodePasswordRequired contract.Code = "OUCH_PASSWORD_REQUIRED"
	CodePasswordRejected contract.Code = "OUCH_PASSWORD_REJECTED"
	CodeTooLarge         contract.Code = "OUCH_TOO_LARGE"
	CodeOutputConflict   contract.Code = "OUCH_OUTPUT_CONFLICT"
)

// WrapError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// CodeError is a refusal with an own code. Text names its message and its hint in the catalog.
type CodeError struct {
	Code   contract.Code
	Text   string
	Path   string
	Detail string
}

func (e *CodeError) Error() string { return fmt.Sprintf("%s: %s: %s", e.Code, e.Path, e.Detail) }

func fail(code contract.Code, text, path string) *CodeError {
	return &CodeError{Code: code, Text: text, Path: path}
}

// UsageError reports an argument or an option that no run accepts. Hint names its catalog entry.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

func invalid(hint, format string, args ...any) *UsageError {
	return &UsageError{hint, fmt.Sprintf(format, args...)}
}

// OverwriteError reports an existing file that the caller did not allow to replace.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

// failures maps the messages of ouch 0.8.3, as sources/ouch-experiments.txt shows them.
// The first match wins, so a cause stands before the general line that ouch prints above it.
var failures = []struct {
	pattern string
	code    contract.Code
	text    string
}{
	{"exceeded configured limit", CodeTooLarge, "too_large"},
	{"password required", CodePasswordRequired, "password_required"},
	{"passwordrequired", CodePasswordRequired, "password_required"},
	{"invalid password", CodePasswordRejected, "password_rejected"},
	{"maybebadpassword", CodePasswordRejected, "password_rejected"},
	{"permission denied", CodePermissionDenied, "permission_denied"},
	{"only archives can have their contents listed", CodeNotListable, "not_listable"},
	{"valid utf-8", CodeUnsupportedInput, "name_not_utf8"},
	// A full disk or another failure of the system says nothing about the archive.
	{"os error", contract.Runtime, "runtime"},
	{"no space left", contract.Runtime, "runtime"},
	{"failed to decompress", CodeInvalidArchive, "invalid_archive"},
	{"invalid zip archive", CodeInvalidArchive, "invalid_archive"},
	{"unsupported zip archive", CodeInvalidArchive, "invalid_archive"},
	{"7z error", CodeInvalidArchive, "invalid_archive"},
	{"bzip3 error", CodeInvalidArchive, "invalid_archive"},
	{"unexpected error in rar archive", CodeInvalidArchive, "invalid_archive"},
	{"unexpected eof", CodeInvalidArchive, "invalid_archive"},
	{"failed to read entire block", CodeInvalidArchive, "invalid_archive"},
	{"numeric field was not a number", CodeInvalidArchive, "invalid_archive"},
	{"archive header checksum mismatch", CodeInvalidArchive, "invalid_archive"},
}

func mapStderr(input string, password bool, stderr []byte) error {
	_, text, found := strings.Cut(string(stderr), "[ERROR] ")
	if !found {
		return fail(contract.Runtime, "runtime", input)
	}
	text = strings.ToLower(text)
	for _, f := range failures {
		if strings.Contains(text, f.pattern) {
			if f.code == CodePasswordRejected && !password {
				return fail(CodePasswordRequired, "password_required", input)
			}
			return fail(f.code, f.text, input)
		}
	}
	return fail(contract.Runtime, "runtime", input)
}

// errShape reports an answer of ouch, or a result on disk, that differs from what the call promised.
func errShape(input, format string, args ...any) error {
	e := fail(contract.Runtime, "runtime", input)
	e.Detail = fmt.Sprintf(format, args...)
	return e
}
