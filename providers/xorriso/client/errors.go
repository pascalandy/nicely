// Package client wraps GNU xorriso behind typed requests, errors, and safe publication of image files.
package client

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/runner"
)

// Own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "XORRISO_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "XORRISO_PERMISSION_DENIED"
	CodeDeviceRefused    contract.Code = "XORRISO_DEVICE_REFUSED"
	CodeInvalidImage     contract.Code = "XORRISO_INVALID_IMAGE"
	CodeEntryNotFound    contract.Code = "XORRISO_ENTRY_NOT_FOUND"
	CodeEntryExists      contract.Code = "XORRISO_ENTRY_EXISTS"
	CodeSessionNotFound  contract.Code = "XORRISO_SESSION_NOT_FOUND"
	CodeUnsafeEntry      contract.Code = "XORRISO_UNSAFE_ENTRY"
	CodeUnsupportedFile  contract.Code = "XORRISO_UNSUPPORTED_FILE"
	CodeEmptyOutput      contract.Code = "XORRISO_EMPTY_OUTPUT"
	CodeOutputExists     contract.Code = "XORRISO_OUTPUT_EXISTS"
	CodeBootLayoutLost   contract.Code = "XORRISO_BOOT_LAYOUT_LOST"
	CodeNoBootData       contract.Code = "XORRISO_NO_BOOT_DATA"
	CodeInputChanged     contract.Code = "XORRISO_INPUT_CHANGED"
	CodeOutputConflict   contract.Code = "XORRISO_OUTPUT_CONFLICT"
)

// Reason selects the message and the hint of an error in the catalog.
type Reason string

// Each reason belongs to one code.
const (
	FileNotFound      Reason = "file_not_found"
	PermissionDenied  Reason = "permission_denied"
	DeviceRefused     Reason = "device_refused"
	InvalidImage      Reason = "invalid_image"
	EntryNotFound     Reason = "entry_not_found"
	EntryExists       Reason = "entry_exists"
	SessionNotFound   Reason = "session_not_found"
	UnsafeEntry       Reason = "unsafe_entry"
	UnsupportedFile   Reason = "unsupported_file"
	EmptyOutput       Reason = "empty_output"
	OutputExists      Reason = "output_exists"
	BootLayoutLost    Reason = "boot_layout_lost"
	NoBootData        Reason = "no_boot_data"
	InputChanged      Reason = "input_changed"
	OutputConflict    Reason = "output_conflict"
	OverwriteRequired Reason = "overwrite_required"
	BadInput          Reason = "bad_input"
	BadOutput         Reason = "bad_output"
	BadFolder         Reason = "bad_folder"
	BadEntry          Reason = "bad_entry"
	BadValue          Reason = "bad_value"
	BadRange          Reason = "bad_range"
	EntryNotFile      Reason = "entry_not_file"
	EntryNotFolder    Reason = "entry_not_folder"
	OutputInside      Reason = "output_inside"
	SamePath          Reason = "same_path"
	NothingToSet      Reason = "nothing_to_set"
	BootTooSmall      Reason = "boot_too_small"
	DamagedContent    Reason = "damaged_content"
)

var codes = map[Reason]contract.Code{
	FileNotFound: CodeFileNotFound, PermissionDenied: CodePermissionDenied, DeviceRefused: CodeDeviceRefused,
	InvalidImage: CodeInvalidImage, EntryNotFound: CodeEntryNotFound, EntryExists: CodeEntryExists,
	SessionNotFound: CodeSessionNotFound, UnsafeEntry: CodeUnsafeEntry, UnsupportedFile: CodeUnsupportedFile,
	EmptyOutput: CodeEmptyOutput, OutputExists: CodeOutputExists, BootLayoutLost: CodeBootLayoutLost,
	NoBootData: CodeNoBootData, InputChanged: CodeInputChanged, OutputConflict: CodeOutputConflict,
	OverwriteRequired: contract.ConfirmationRequired, DamagedContent: CodeInvalidImage,
}

// SubjectError is a refusal. Subject is the path, the entry, or the value that it names.
type SubjectError struct {
	Reason  Reason
	Subject string
}

func (e *SubjectError) Error() string { return string(e.Reason) + ": " + e.Subject }

// Code returns the code of the refusal. A reason without an own code is a usage error.
func (e *SubjectError) Code() contract.Code {
	if code, ok := codes[e.Reason]; ok {
		return code
	}
	return contract.UsageInvalid
}

// WrapOutcomeError carries an outcome that is already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// RuntimeError is a failure that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "xorriso failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

func refuse(reason Reason, subject string) error { return &SubjectError{reason, subject} }

func broken(text string) error { return &RuntimeError{errors.New(text)} }

func isTyped(err error) bool {
	var subject *SubjectError
	var wrapped *WrapOutcomeError
	var failed *RuntimeError
	return errors.As(err, &subject) || errors.As(err, &wrapped) || errors.As(err, &failed)
}

// stopped reports the signal that ended ctx, or nil.
func stopped(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return &WrapOutcomeError{contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
}

// fileError maps a failed file operation. Any other failure gets the reason of the caller.
func fileError(err error, path string, other Reason) error {
	switch {
	case isTyped(err):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return refuse(FileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return refuse(PermissionDenied, path)
	case other == "":
		return &RuntimeError{err}
	}
	return refuse(other, path)
}

// outputError maps a failure of platform.FileOutput.
func outputError(err error, path string, other Reason) error {
	switch {
	case isTyped(err):
		return err
	case errors.Is(err, fs.ErrExist):
		return refuse(OverwriteRequired, path)
	case errors.Is(err, platform.ErrOutputChanged):
		return refuse(OutputConflict, path)
	case errors.Is(err, fs.ErrPermission):
		return refuse(PermissionDenied, path)
	case other == "":
		return &RuntimeError{err}
	}
	return refuse(other, path)
}

func publishError(ctx context.Context, err error, path string) error {
	if err == nil {
		return nil
	}
	if stop := stopped(ctx); stop != nil {
		return stop
	}
	return outputError(err, path, "")
}

// diagnostics maps a part of a stderr line. The files in sources show each one.
var diagnostics = []struct {
	text   string
	reason Reason
}{
	{"Cannot find path ", EntryNotFound},
	{"Failed to find \"session\"", SessionNotFound},
	{"Cannot read ISO image tree", InvalidImage},
	{"Malformed ACL entries", BadValue},
	{"Unrecognizable or faulty permission mode", BadValue},
	{"Text too long", BadValue},
}

// failure maps the first known line of stderr. subject is what the caller knows.
func failure(subject string, stderr []byte) error {
	for line := range strings.Lines(string(stderr)) {
		for _, rule := range diagnostics {
			if strings.Contains(line, rule.text) {
				return refuse(rule.reason, subject)
			}
		}
	}
	return broken("unknown message")
}
