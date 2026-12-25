package client

import (
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "DDRESCUE_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "DDRESCUE_PERMISSION_DENIED"
	CodeInvalidMap       contract.Code = "DDRESCUE_INVALID_MAP"
	CodeFilesMismatch    contract.Code = "DDRESCUE_FILES_MISMATCH"
	CodeNothingToDo      contract.Code = "DDRESCUE_NOTHING_TO_DO"
	CodeNothingRescued   contract.Code = "DDRESCUE_NOTHING_RESCUED"
	CodeOutputConflict   contract.Code = "DDRESCUE_OUTPUT_CONFLICT"
)

// Refusal is a failure with its code. ddrescue gives one exit code for many causes.
// So the client finds each cause that a caller can fix before the run. A failed run is RUNTIME.
type Refusal struct {
	Code contract.Code
	// Path names the file at fault. Field names the argument or flag of a USAGE_INVALID.
	Path, Field string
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

// typed reports whether an error already has its code.
func typed(err error) bool {
	var refusal *Refusal
	var outcome *OutcomeError
	return errors.As(err, &refusal) || errors.As(err, &outcome)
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
