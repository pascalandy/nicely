package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"syscall"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "WIREGUARD_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "WIREGUARD_PERMISSION_DENIED"
	CodeInvalidKey       contract.Code = "WIREGUARD_INVALID_KEY"
	CodeOutputExists     contract.Code = "WIREGUARD_OUTPUT_EXISTS"
	CodeOutputNotPrivate contract.Code = "WIREGUARD_OUTPUT_NOT_PRIVATE"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// FileError reports a refusal about one file under the code that names its fix.
type FileError struct {
	Code contract.Code
	Path string
}

func (e *FileError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// PathError reports a path that no command can use. Output tells which argument holds it.
type PathError struct {
	Path   string
	Output bool
}

func (e *PathError) Error() string { return "unusable path: " + e.Path }

// RuntimeError reports a failure that no rule maps. Reason never holds a key.
type RuntimeError struct{ Reason string }

func (e *RuntimeError) Error() string { return "wg failed: " + e.Reason }

// invalidKey holds the refusals of wg pubkey that sources/wg-experiments.txt records.
var invalidKey = [][]byte{
	[]byte("Key is not the correct length or format"),
	[]byte("Trailing characters found after key"),
}

func mapFailure(exit int, stderr []byte, input string) error {
	for _, pattern := range invalidKey {
		if exit == 1 && input != "" && bytes.Contains(stderr, pattern) {
			return &FileError{Code: CodeInvalidKey, Path: input}
		}
	}
	return &RuntimeError{Reason: fmt.Sprintf("exit %d", exit)}
}

func inputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &FileError{Code: CodeFileNotFound, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &FileError{Code: CodePermissionDenied, Path: path}
	}
	return &PathError{Path: path}
}

// checkError maps a refusal of the destination before the run, when no work was done.
func checkError(path string, err error) error {
	if errors.Is(err, fs.ErrExist) {
		return &FileError{Code: CodeOutputExists, Path: path}
	}
	return &PathError{Path: path, Output: true}
}

// publishError maps a destination that the publication cannot use. Any other failure, such as a full disk, stays as it is.
func publishError(path string, err error) error {
	for _, refusal := range []error{fs.ErrExist, fs.ErrNotExist, fs.ErrPermission, fs.ErrInvalid, syscall.ENOTDIR, syscall.ELOOP, syscall.ENAMETOOLONG} {
		if errors.Is(err, refusal) {
			return checkError(path, err)
		}
	}
	return err
}
