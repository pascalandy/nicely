package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "OPENVPN_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "OPENVPN_PERMISSION_DENIED"
	CodeInvalidServerKey contract.Code = "OPENVPN_INVALID_SERVER_KEY"
	CodeOutputExists     contract.Code = "OPENVPN_OUTPUT_EXISTS"
	CodeOutputNotPrivate contract.Code = "OPENVPN_OUTPUT_NOT_PRIVATE"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// FileError reports a refusal about a file under the code that names its fix.
type FileError struct {
	Code contract.Code
	Path string
}

func (e *FileError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// UsageError reports an invalid argument. Field selects the message and the hint.
type UsageError struct{ Field, Value string }

func (e *UsageError) Error() string { return "invalid " + e.Field }

// RuntimeError reports a failure of openvpn that no rule maps.
type RuntimeError struct{ Reason string }

func (e *RuntimeError) Error() string { return "openvpn failed: " + e.Reason }

// logRules maps the messages that sources/openvpn-experiments.txt records.
var logRules = []struct {
	exit    int
	pattern string
	code    contract.Code
}{
	{1, "ERROR: invalid tls-crypt-v2 server key format", CodeInvalidServerKey},
}

// mapFailure reads both streams, because openvpn writes its errors on stdout.
func mapFailure(exit int, stdout, stderr []byte, input string) error {
	for _, rule := range logRules {
		if exit == rule.exit && (bytes.Contains(stdout, []byte(rule.pattern)) || bytes.Contains(stderr, []byte(rule.pattern))) {
			return &FileError{Code: rule.code, Path: input}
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
	default:
		return &UsageError{Field: "server_key", Value: path}
	}
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &FileError{Code: CodeOutputExists, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &FileError{Code: CodePermissionDenied, Path: path}
	default:
		return &UsageError{Field: "output", Value: path}
	}
}

// publishError maps a failure after the first check, when the file name was already good.
func publishError(path string, err error) error {
	var wrapped *WrapOutcomeError
	var file *FileError
	var failed *RuntimeError
	switch {
	case errors.As(err, &wrapped), errors.As(err, &file), errors.As(err, &failed):
		return err
	case errors.Is(err, fs.ErrExist), errors.Is(err, fs.ErrPermission):
		return outputError(path, err)
	default:
		return &RuntimeError{Reason: "the key file is not published"}
	}
}
