package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeFileNotFound     contract.Code = "TESTDISK_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "TESTDISK_PERMISSION_DENIED"
	CodeInvalidImage     contract.Code = "TESTDISK_INVALID_IMAGE"
	CodeUnsupportedImage contract.Code = "TESTDISK_UNSUPPORTED_IMAGE"
	CodeOutputConflict   contract.Code = "TESTDISK_OUTPUT_CONFLICT"
)

// WrapError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// PathError refuses one path for the reason that Code names.
type PathError struct {
	Code contract.Code
	Path string
}

func (e *PathError) Error() string { return string(e.Code) + ": " + e.Path }

// FormatError refuses a disk image that is not raw.
type FormatError struct {
	Path, Format string
	Compressed   bool
}

func (e *FormatError) Error() string { return e.Format + " image: " + e.Path }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports a wrong argument. Hint names its hint in the catalog.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure or an output that the client does not know.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "testdisk: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// failures maps the cause that testdisk 7.2 prints on stdout, as sources/testdisk-runs.txt shows
// for none.img and for tiny.img without read permission.
var failures = []struct {
	cause string
	code  contract.Code
}{
	{"No such file or directory", CodeFileNotFound},
	{"Permission denied", CodePermissionDenied},
}

// mapFailure reads the last line, because a path can hold the text of a cause.
func mapFailure(path string, stdout []byte) error {
	text := strings.TrimSpace(string(stdout))
	if strings.Contains(text, "Unable to open file or device ") {
		for _, f := range failures {
			if strings.HasSuffix(text, ": "+f.cause) {
				return &PathError{f.code, path}
			}
		}
	}
	return &RuntimeError{errors.New("unknown failure")}
}

func mapInput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &PathError{CodeFileNotFound, path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, path}
	}
	return &UsageError{"image", err.Error()}
}

// mapOutput maps an error of the output, before the call and after it.
func mapOutput(path string, err error, published bool) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &PathError{CodeOutputConflict, path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{CodePermissionDenied, path}
	case published:
		return &RuntimeError{err}
	}
	return &UsageError{"output", err.Error()}
}
