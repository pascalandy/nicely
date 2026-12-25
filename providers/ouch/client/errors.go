package client

import (
	"fmt"
	"regexp"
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

// failures maps the messages of ouch 0.8.3, as sources/ouch-experiments.txt and sources/ouch-review-runs.txt show them.
// Each pattern starts at a line, so a name inside a message decides nothing.
// The first match wins, so a cause stands before the general line that ouch prints above it.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
	text    string
}{
	{regexp.MustCompile(`(?m)^(io\(.*)?decompression output exceeded configured limit`), CodeTooLarge, "too_large"},
	{regexp.MustCompile(`(?m)^password ?required`), CodePasswordRequired, "password_required"},
	{regexp.MustCompile(`(?m)^(invalid password$|maybebadpassword\()`), CodePasswordRejected, "password_rejected"},
	{regexp.MustCompile(`(?m)^(failed to open file : )?permission denied( \(os error 13\))?$`), CodePermissionDenied, "permission_denied"},
	{regexp.MustCompile(`(?m)^only archives can have their contents listed`), CodeNotListable, "not_listable"},
	{regexp.MustCompile(`(?m)^zip archives require files to have valid utf-8`), CodeUnsupportedInput, "name_not_utf8"},
	// A full disk or another failure of the system says nothing about the archive.
	{regexp.MustCompile(`(?m)\(os error \d+\)$`), contract.Runtime, "runtime"},
	{regexp.MustCompile(`(?m)^(trying to unpack outside of destination path|refusing to )`), CodeUnsafeArchive, "leaves_folder"},
	{regexp.MustCompile(`(?m)^(failed to decompress$|invalid zip archive|unsupported zip archive|7z error|bzip3 error|unexpected error in (rar|zip) archive|unexpected eof|failed to read entire block|archive header checksum mismatch|numeric field )`), CodeInvalidArchive, "invalid_archive"},
}

var (
	// ouch stops with a panic of Rust on some damaged bz3 files.
	panicked = regexp.MustCompile(`(?m)^thread '[^']*' (\(\d+\) )?panicked at `)
	quoted   = regexp.MustCompile("`[^`]*`")
	// named holds the lines that end in a name of the caller or of the archive.
	named  = regexp.MustCompile(`(?m)^(failed to decompress) .*$`)
	about  = regexp.MustCompile(`(?m)^(link|entry|path|files are not archives|files with invalid paths): .*$`)
	bullet = regexp.MustCompile(`(?m)^ - `)
)

func mapStderr(input string, password bool, stderr []byte) error {
	_, text, found := strings.Cut(string(stderr), "[ERROR] ")
	if !found && panicked.Match(stderr) {
		return fail(CodeInvalidArchive, "invalid_archive", input)
	}
	if !found {
		return fail(contract.Runtime, "runtime", input)
	}
	text = bullet.ReplaceAllString(strings.ToLower(quoted.ReplaceAllString(text, "")), "")
	text = about.ReplaceAllString(named.ReplaceAllString(text, "$1"), "")
	for _, f := range failures {
		if f.pattern.MatchString(text) {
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
