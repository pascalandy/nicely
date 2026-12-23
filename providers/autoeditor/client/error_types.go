// Package client runs auto-editor and maps its output to typed results.
package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound       = "AUTOEDITOR_FILE_NOT_FOUND"
	CodeInvalidMedia       = "AUTOEDITOR_INVALID_MEDIA"
	CodeEmptyTimeline      = "AUTOEDITOR_EMPTY_TIMELINE"
	CodeWhisperModelFailed = "AUTOEDITOR_WHISPER_MODEL_FAILED"
	CodeDownloadFailed     = "AUTOEDITOR_DOWNLOAD_FAILED"
	WarnAutoEditorWarnings = "AUTOEDITOR_WARNINGS"
)

type FileNotFoundError struct {
	Path   string
	Reason string
}

func (e *FileNotFoundError) Error() string  { return e.Reason }
func (e *FileNotFoundError) Code() string   { return CodeFileNotFound }
func (e *FileNotFoundError) Detail() string { return e.Reason }

type InvalidMediaError struct {
	Path   string
	Reason string
}

func (e *InvalidMediaError) Error() string  { return e.Reason }
func (e *InvalidMediaError) Code() string   { return CodeInvalidMedia }
func (e *InvalidMediaError) Detail() string { return e.Reason }

type EmptyTimelineError struct{ Reason string }

func (e *EmptyTimelineError) Error() string  { return e.Reason }
func (e *EmptyTimelineError) Code() string   { return CodeEmptyTimeline }
func (e *EmptyTimelineError) Detail() string { return e.Reason }

type WhisperModelFailedError struct{ Reason string }

func (e *WhisperModelFailedError) Error() string  { return e.Reason }
func (e *WhisperModelFailedError) Code() string   { return CodeWhisperModelFailed }
func (e *WhisperModelFailedError) Detail() string { return e.Reason }

type DownloadFailedError struct{ Reason string }

func (e *DownloadFailedError) Error() string  { return e.Reason }
func (e *DownloadFailedError) Code() string   { return CodeDownloadFailed }
func (e *DownloadFailedError) Detail() string { return e.Reason }

type AuthRejectedError struct{ Reason string }

func (e *AuthRejectedError) Error() string  { return e.Reason }
func (e *AuthRejectedError) Code() string   { return string(contract.AuthRejected) }
func (e *AuthRejectedError) Detail() string { return e.Reason }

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
