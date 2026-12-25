// Package client runs 7z behind typed requests, typed errors, and safe publication.
package client

import (
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider.
const (
	CodeFileNotFound      contract.Code = "SEVENZIP_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "SEVENZIP_PERMISSION_DENIED"
	CodeInvalidArchive    contract.Code = "SEVENZIP_INVALID_ARCHIVE"
	CodePasswordRequired  contract.Code = "SEVENZIP_PASSWORD_REQUIRED"
	CodePasswordWrong     contract.Code = "SEVENZIP_PASSWORD_WRONG"
	CodeEntryNotFound     contract.Code = "SEVENZIP_ENTRY_NOT_FOUND"
	CodeEntryExists       contract.Code = "SEVENZIP_ENTRY_EXISTS"
	CodeOutputExists      contract.Code = "SEVENZIP_OUTPUT_EXISTS"
	CodeEmptyOutput       contract.Code = "SEVENZIP_EMPTY_OUTPUT"
	CodeUnsupportedChange contract.Code = "SEVENZIP_UNSUPPORTED_CHANGE"
	CodeUnsafeLink        contract.Code = "SEVENZIP_UNSAFE_LINK"
	CodeChecksumMismatch  contract.Code = "SEVENZIP_CHECKSUM_MISMATCH"
	CodeOutputConflict    contract.Code = "SEVENZIP_OUTPUT_CONFLICT"
)

// Error is a failure with a known code. Path names the file or the entry that it is about.
// Hint is the last word of a catalog ID, for a usage error only.
type Error struct {
	Code contract.Code
	Path string
	Hint string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Path }

// OutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the wrapped program" }

func fail(code contract.Code, path string) error { return &Error{Code: code, Path: path} }

func usage(hint, value string) error {
	return &Error{Code: contract.UsageInvalid, Hint: hint, Path: value}
}

func broken(what string) error { return &Error{Code: contract.Runtime, Path: what} }

// failures maps the messages of 7z 26.06, in the order that decides. The first match wins.
// Each pattern is a line of sources/7z-failures.txt or of sources/7z-review-runs.txt.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
}{
	{regexp.MustCompile(`(?m)^ERROR: (Wrong password|Data Error in encrypted file\. Wrong password\?) : |Cannot open encrypted archive\. Wrong password\?$`), CodePasswordWrong},
	{unsafeEntry, CodeUnsafeLink},
	{regexp.MustCompile(`(?m)^Duplicate filename on disk:$`), contract.UsageInvalid},
	{regexp.MustCompile(`(?m)Cannot open the file as (\[[^\]]+\] )?archive$|^(Unexpected end of archive|Is not archive|Headers Error)$|^ERROR: (CRC Failed|Data Error|Unexpected end of data|There are some data after the end of the payload data) : `), CodeInvalidArchive},
	{regexp.MustCompile(`(?m)^(WARNING|ERROR): (Cannot open input file : )?errno=2 : `), CodeFileNotFound},
	{regexp.MustCompile(`(?m)^(WARNING|ERROR): (Cannot open input file : )?errno=13 : `), CodePermissionDenied},
}

// unsafeEntry names a link that 7z refuses, or an entry below a link that 7z wrote before.
var unsafeEntry = regexp.MustCompile(`(?m)^ERROR: (?:Dangerous link path was ignored|Cannot create hard link : errno=\d+ : [^:]+|Cannot open output file : errno=20 : [^:]+) : ([^\n]+?)(?: : [^\n]*)?$`)

// The lines of a check of a checksum file: a file that differs, and a listed file that is gone.
var (
	mismatch = regexp.MustCompile(`(?m)^ERROR: CRC Failed : (.+)$`)
	missing  = regexp.MustCompile(`(?m)^ERROR: Cannot open input file : errno=2 : [^:]+ : (.+)$`)
)

// warning is the line about an input that 7z skips.
var warning = regexp.MustCompile(`(?m)^WARNING: errno=(\d+) : `)

// named reads the file that 7z names on the line after its message.
var named = regexp.MustCompile(`(?m)^(?:WARNING|ERROR): errno=\d+ : [^\n]*\n([^\n]+)$`)

func mapFailure(path string, r result) error {
	text := r.stderr + "\n" + string(r.stdout)
	if r.exit == exitBreak && strings.Contains(text, "Enter password") {
		return fail(CodePasswordRequired, path)
	}
	for _, f := range failures {
		if !f.pattern.MatchString(text) {
			continue
		}
		if f.code == contract.UsageInvalid {
			return usage("duplicate", path)
		}
		if m := named.FindStringSubmatch(r.stderr); m != nil && (f.code == CodeFileNotFound || f.code == CodePermissionDenied) {
			path = m[1]
		}
		return fail(f.code, path)
	}
	return broken("7z exit")
}

// checkInput accepts a regular file, and a folder when folders is set.
func checkInput(path string, folders bool) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, path)
	case folders && isFolder(path):
		return nil
	}
	return usage("input", path)
}

func outputError(path string, err error) error {
	var own *Error
	var outcome *OutcomeError
	switch {
	case errors.As(err, &own), errors.As(err, &outcome):
		return err
	case errors.Is(err, fs.ErrExist):
		return fail(contract.ConfirmationRequired, path)
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, path)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid), errors.Is(err, platform.ErrSamePath):
		return usage("output", path)
	}
	return broken(err.Error())
}
