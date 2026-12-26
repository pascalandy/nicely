package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid   contract.Code = "KEPUBIFY_INPUT_INVALID"
	CodeInputEncrypted contract.Code = "KEPUBIFY_INPUT_ENCRYPTED"
	CodeInputKepub     contract.Code = "KEPUBIFY_INPUT_KEPUB"
	CodeOutputConflict contract.Code = "KEPUBIFY_OUTPUT_CONFLICT"
)

// errDrift reports a result that kepubify 5.1.0 never gives.
var errDrift = errors.New("unexpected result of kepubify")

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// BookError reports a file that is no whole EPUB book. Cause ends a catalog ID.
type BookError struct{ Path, Cause string }

func (e *BookError) Error() string { return "bad book: " + e.Path }

// EncryptedError reports a book whose content is encrypted.
type EncryptedError struct{ Path string }

func (e *EncryptedError) Error() string { return "encrypted book: " + e.Path }

// KepubError reports a book that is already a KEPUB.
type KepubError struct{ Path string }

func (e *KepubError) Error() string { return "already a KEPUB: " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

func damaged(cause string) error { return &BookError{Cause: cause} }

// named puts the path of the caller in an error on the private copy.
func named(path string, err error) error {
	var book *BookError
	var locked *EncryptedError
	switch {
	case errors.As(err, &book):
		return &BookError{path, book.Cause}
	case errors.As(err, &locked):
		return &EncryptedError{path}
	}
	return err
}

// bookErrors holds the stderr texts of sources/kepubify-output-experiments.txt that blame the book.
var bookErrors = []struct{ text, cause string }{
	{": read source EPUB: ", "package"},
}

func mapStderr(input string, stderr []byte) error {
	for _, row := range bookErrors {
		if bytes.Contains(stderr, []byte(row.text)) {
			return &BookError{input, row.cause}
		}
	}
	return errors.New("kepubify failed")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}
