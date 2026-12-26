// Package client runs unrar behind typed requests and typed errors, and publishes only checked files.
package client

import (
	"errors"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "UNRAR_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "UNRAR_PERMISSION_DENIED"
	CodeInvalidArchive   contract.Code = "UNRAR_INVALID_ARCHIVE"
	CodeVolumeMissing    contract.Code = "UNRAR_VOLUME_MISSING"
	CodePasswordRequired contract.Code = "UNRAR_PASSWORD_REQUIRED"
	CodePasswordWrong    contract.Code = "UNRAR_PASSWORD_WRONG"
	CodeEntryNotFound    contract.Code = "UNRAR_ENTRY_NOT_FOUND"
	CodeEmptyEntry       contract.Code = "UNRAR_EMPTY_ENTRY"
	CodeUnsafeEntry      contract.Code = "UNRAR_UNSAFE_ENTRY"
	CodeOutputExists     contract.Code = "UNRAR_OUTPUT_EXISTS"
	CodeOutputConflict   contract.Code = "UNRAR_OUTPUT_CONFLICT"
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

// failures maps the messages of unrar 7.30, in the order that decides. The first match wins.
// Each pattern is a line of sources/unrar-runs.txt.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
}{
	{regexp.MustCompile(`(?m)^(Incorrect password for |Checksum error in the encrypted file |Enter password \(will not be echoed\) for )`), CodePasswordWrong},
	{regexp.MustCompile(`(?m)^(Cannot find volume |WARNING: You need to start extraction from a previous volume )`), CodeVolumeMissing},
	{unsafeEntry, CodeUnsafeEntry},
	{regexp.MustCompile(`(?m)^(Unexpected end of archive|Corrupt header is found|ERROR: Bad archive .*|ERROR: Corrupt .* data block|Main archive header is corrupt|Unknown method in .*)$| is not RAR archive$| - (checksum error|the file header is corrupt)$`), CodeInvalidArchive},
}

var unsafeEntry = regexp.MustCompile(`(?m)^Skipping the potentially unsafe (.*?) -> `)

var checksumError = regexp.MustCompile(`(?m) - checksum error$`)

func (c *Client) mapFailure(path string, r result) error {
	text := r.stderr
	if len(r.stdout) < 4096 {
		text += "\n" + string(r.stdout) // Only l reports a file that is no archive, on stdout.
	}
	for _, f := range failures {
		if !f.pattern.MatchString(text) {
			continue
		}
		if f.code == CodePasswordWrong && c.password == "" {
			return fail(CodePasswordRequired, path)
		}
		if f.code == CodeUnsafeEntry {
			path = f.pattern.FindStringSubmatch(text)[1]
		}
		return fail(f.code, path)
	}
	return broken("unrar exit")
}

// checkArchive accepts one file. unrar reads * and ? in its path as a mask that can name more archives.
func checkArchive(path string) error {
	if strings.ContainsAny(path, "*?") {
		return usage("mask", path)
	}
	return checkInput(path)
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, path)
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

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
