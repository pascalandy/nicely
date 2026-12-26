package client

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "VERACRYPT_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "VERACRYPT_PERMISSION_DENIED"
	CodeInvalidPassword  contract.Code = "VERACRYPT_INVALID_PASSWORD"
	CodeOutputExists     contract.Code = "VERACRYPT_OUTPUT_EXISTS"
	CodeNoSpace          contract.Code = "VERACRYPT_NO_SPACE"
	CodeSelfTestFailed   contract.Code = "VERACRYPT_SELF_TEST_FAILED"
)

// OutcomeError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the SDK" }

// VersionError reports a veracrypt that is too old, or that gives no version when Found is empty.
type VersionError struct{ Found string }

func (e *VersionError) Error() string { return "unsupported version " + e.Found }

// CodeError is a refusal with an own code. Path is empty when no file is the cause.
type CodeError struct {
	Code contract.Code
	Path string
}

func (e *CodeError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure that no rule maps.
type RuntimeError struct{ Detail string }

func (e *RuntimeError) Error() string { return e.Detail }

// failures maps the messages of VeraCrypt 1.26.31.
// sources/veracrypt-experiments.txt shows the size and the password rows. sources/veracrypt-source.txt shows the others.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
}{
	// The provider checks the lower limit first, so this message means more than the free space.
	{regexp.MustCompile(`(?m)^Error: Incorrect volume size$`), CodeNoSpace},
	{regexp.MustCompile(`(?m)^Error: No space left on device`), CodeNoSpace},
	{regexp.MustCompile(`(?m)^Error: The password from standard input is (not valid|too long)`), CodeInvalidPassword},
	{regexp.MustCompile(`(?m)^Error: The entered password is too long`), CodeInvalidPassword},
	{regexp.MustCompile(`(?m)^Error: (VeraCrypt::)?TestFailed\b`), CodeSelfTestFailed},
}

func mapFailure(exit int, stderr []byte) error {
	for _, f := range failures {
		if f.pattern.Match(stderr) {
			return &CodeError{Code: f.code}
		}
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(stderr)), "\n")
	return &RuntimeError{fmt.Sprintf("exit %d: %s", exit, line)}
}

// outputError maps a failure to check, write, or publish the new file.
func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist), errors.Is(err, platform.ErrOutputChanged):
		return &CodeError{CodeOutputExists, path}
	case errors.Is(err, fs.ErrPermission):
		return &CodeError{CodePermissionDenied, path}
	case errors.Is(err, syscall.ENOSPC), errors.Is(err, syscall.EDQUOT):
		return &CodeError{CodeNoSpace, path}
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid), errors.Is(err, syscall.ENOTDIR):
		return &UsageError{"output", "the new file needs a name that is free, in a folder that exists"}
	}
	var refused *CodeError
	if errors.As(err, &refused) && refused.Path == "" {
		return &CodeError{refused.Code, path}
	}
	return err
}
