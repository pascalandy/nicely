package client

import (
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "GPSBABEL_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "GPSBABEL_PERMISSION_DENIED"
	CodeInvalidInput     contract.Code = "GPSBABEL_INVALID_INPUT"
	CodeInvalidVertices  contract.Code = "GPSBABEL_INVALID_VERTICES"
	CodeNoData           contract.Code = "GPSBABEL_NO_DATA"
	CodeFilterRefused    contract.Code = "GPSBABEL_FILTER_REFUSED"
	CodeEmptyResult      contract.Code = "GPSBABEL_EMPTY_RESULT"
	CodeOutputRefused    contract.Code = "GPSBABEL_OUTPUT_REFUSED"
	CodePointsLost       contract.Code = "GPSBABEL_POINTS_LOST"
	CodeNoMatch          contract.Code = "GPSBABEL_NO_MATCH"
	CodeOutputConflict   contract.Code = "GPSBABEL_OUTPUT_CONFLICT"
)

// Refusal is a failure with its code. gpsbabel exits 1 for every cause. So each phase of a call is a run
// of its own, and the phase that fails gives the code. No code depends on the text of a message.
type Refusal struct {
	Code contract.Code
	// Path names the file at fault. Field names the argument or flag of a USAGE_INVALID.
	Path, Field string
	Lost        int
	Err         error
}

func (e *Refusal) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return string(e.Code)
}

func (e *Refusal) Unwrap() error { return e.Err }

// OutcomeError carries an answer that the SDK made, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the wrapped program" }

func usage(field, detail string) error {
	return &Refusal{Code: contract.UsageInvalid, Field: field, Err: errors.New(detail)}
}

func failed(err error) error { return &Refusal{Code: contract.Runtime, Err: err} }

func typed(err error) bool {
	var refusal *Refusal
	var outcome *OutcomeError
	return errors.As(err, &refusal) || errors.As(err, &outcome)
}

// checkInput accepts only a regular file that the user can read. So no port of a receiver passes.
func checkInput(field, path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &Refusal{Code: CodeFileNotFound, Path: path, Err: err}
	case errors.Is(err, fs.ErrPermission):
		return &Refusal{Code: CodePermissionDenied, Path: path, Err: err}
	}
	return usage(field, err.Error())
}

// outputError gives the code of a failed check or publication of an output.
func outputError(path string, err, other error) error {
	switch {
	case typed(err):
		return err
	case errors.Is(err, fs.ErrExist):
		return &Refusal{Code: contract.ConfirmationRequired, Path: path, Err: err}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Refusal{Code: CodeOutputConflict, Path: path, Err: err}
	case errors.Is(err, fs.ErrPermission):
		return &Refusal{Code: CodePermissionDenied, Path: path, Err: err}
	}
	return other
}
