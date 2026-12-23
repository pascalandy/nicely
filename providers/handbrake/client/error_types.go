// Package client runs HandBrakeCLI and maps its output to typed results.
package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound        = "HANDBRAKE_FILE_NOT_FOUND"
	CodeNoTitle             = "HANDBRAKE_NO_TITLE"
	CodeInvalidPreset       = "HANDBRAKE_INVALID_PRESET"
	CodePresetImportFailed  = "HANDBRAKE_PRESET_IMPORT_FAILED"
	CodeInvalidQueue        = "HANDBRAKE_INVALID_QUEUE"
	CodeIncompatibleOptions = "HANDBRAKE_INCOMPATIBLE_OPTIONS"
	CodeHardwareUnavailable = "HANDBRAKE_HARDWARE_UNAVAILABLE"
	CodeEncodeFailed        = "HANDBRAKE_ENCODE_FAILED"
)

type FileNotFoundError struct {
	Path   string
	Reason string
}

func (e *FileNotFoundError) Error() string  { return e.Reason }
func (e *FileNotFoundError) Code() string   { return CodeFileNotFound }
func (e *FileNotFoundError) Detail() string { return e.Reason }

type NoTitleError struct{ Reason string }

func (e *NoTitleError) Error() string  { return e.Reason }
func (e *NoTitleError) Code() string   { return CodeNoTitle }
func (e *NoTitleError) Detail() string { return e.Reason }

type InvalidPresetError struct {
	Preset string
	Reason string
}

func (e *InvalidPresetError) Error() string  { return e.Reason }
func (e *InvalidPresetError) Code() string   { return CodeInvalidPreset }
func (e *InvalidPresetError) Detail() string { return e.Reason }

type PresetImportError struct{ Reason string }

func (e *PresetImportError) Error() string  { return e.Reason }
func (e *PresetImportError) Code() string   { return CodePresetImportFailed }
func (e *PresetImportError) Detail() string { return e.Reason }

type InvalidQueueError struct{ Reason string }

func (e *InvalidQueueError) Error() string  { return e.Reason }
func (e *InvalidQueueError) Code() string   { return CodeInvalidQueue }
func (e *InvalidQueueError) Detail() string { return e.Reason }

type IncompatibleOptionsError struct{ Reason string }

func (e *IncompatibleOptionsError) Error() string  { return e.Reason }
func (e *IncompatibleOptionsError) Code() string   { return CodeIncompatibleOptions }
func (e *IncompatibleOptionsError) Detail() string { return e.Reason }

type HardwareUnavailableError struct{ Reason string }

func (e *HardwareUnavailableError) Error() string  { return e.Reason }
func (e *HardwareUnavailableError) Code() string   { return CodeHardwareUnavailable }
func (e *HardwareUnavailableError) Detail() string { return e.Reason }

type EncodeFailedError struct{ Reason string }

func (e *EncodeFailedError) Error() string  { return e.Reason }
func (e *EncodeFailedError) Code() string   { return CodeEncodeFailed }
func (e *EncodeFailedError) Detail() string { return e.Reason }

type UsageError struct {
	Name     string
	Reason   string
	Outside  string
	HintKey  string
	HintData map[string]any
}

func (e *UsageError) Error() string  { return e.Reason }
func (e *UsageError) Code() string   { return string(contract.UsageInvalid) }
func (e *UsageError) Detail() string { return e.Reason }
func (e *UsageError) Field() string  { return e.Name }

type ConfirmationRequiredError struct {
	Path   string
	Reason string
}

func (e *ConfirmationRequiredError) Error() string  { return e.Reason }
func (e *ConfirmationRequiredError) Code() string   { return string(contract.ConfirmationRequired) }
func (e *ConfirmationRequiredError) Detail() string { return e.Reason }

type RuntimeError struct{ Reason string }

func (e *RuntimeError) Error() string  { return e.Reason }
func (e *RuntimeError) Code() string   { return string(contract.Runtime) }
func (e *RuntimeError) Detail() string { return e.Reason }

type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return e.Detail() }

func (e *WrapOutcomeError) Code() string {
	return string(contract.Core.Decide(e.Outcome).Lead)
}

func (e *WrapOutcomeError) Detail() string {
	if len(e.Outcome.Errors) > 0 && e.Outcome.Errors[0].Message != "" {
		return e.Outcome.Errors[0].Message
	}
	return e.Code()
}
