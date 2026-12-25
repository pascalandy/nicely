package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeDataTooLarge   contract.Code = "QRENCODE_DATA_TOO_LARGE"
	CodeOutputConflict contract.Code = "QRENCODE_OUTPUT_CONFLICT"
	CodePartialOutput  contract.Code = "QRENCODE_PARTIAL_OUTPUT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option, input, or destination. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// TooLargeError reports data that no allowed symbol can hold.
type TooLargeError struct{}

func (e *TooLargeError) Error() string { return "data too large for the symbol" }

// OverwriteRequiredError lists the occupied outputs that the caller did not allow to replace.
type OverwriteRequiredError struct{ Paths []string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Paths[0] }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

// PartialError reports a split that stopped after it published some of its files.
type PartialError struct {
	Path        string
	Done, Total int
	Cause       error
}

func (e *PartialError) Error() string { return "partial output: " + e.Cause.Error() }
func (e *PartialError) Unwrap() error { return e.Cause }

// tooLarge holds the start of each refusal in sources/qrencode-experiments.txt that means too much data.
var tooLarge = []string{"Failed to encode the input data: Input data too large", "Input data is too large."}

func mapStderr(stderr []byte) error {
	text := strings.TrimSpace(string(stderr))
	for _, start := range tooLarge {
		if strings.HasPrefix(text, start) {
			return &TooLargeError{}
		}
	}
	return errors.New("qrencode failed")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{[]string{path}}
	}
	return err
}
