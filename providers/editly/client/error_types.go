// Package client runs editly and maps its output to typed results.
package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound         = "EDITLY_FILE_NOT_FOUND"
	CodeInvalidSpec          = "EDITLY_INVALID_SPEC"
	CodeInvalidClip          = "EDITLY_INVALID_CLIP"
	CodeInvalidTransition    = "EDITLY_INVALID_TRANSITION"
	CodeRemoteRequestsDenied = "EDITLY_REMOTE_REQUESTS_DENIED"
	CodeDisplayUnavailable   = "EDITLY_DISPLAY_UNAVAILABLE"
)

type FileNotFoundError struct {
	Path   string
	Reason string
}

func (e *FileNotFoundError) Error() string  { return e.Reason }
func (e *FileNotFoundError) Code() string   { return CodeFileNotFound }
func (e *FileNotFoundError) Detail() string { return e.Reason }

type InvalidSpecError struct {
	Reason     string
	MsgKey     string
	Field      string
	Layer      string
	Outside    string
	OutsideErr error
	HintKey    string
}

func (e *InvalidSpecError) Error() string  { return e.Reason }
func (e *InvalidSpecError) Code() string   { return CodeInvalidSpec }
func (e *InvalidSpecError) Detail() string { return e.Reason }

type InvalidClipError struct {
	Path    string
	Reason  string
	Outside string
}

func (e *InvalidClipError) Error() string  { return e.Reason }
func (e *InvalidClipError) Code() string   { return CodeInvalidClip }
func (e *InvalidClipError) Detail() string { return e.Reason }

type InvalidTransitionError struct {
	Name   string
	Reason string
}

func (e *InvalidTransitionError) Error() string  { return e.Reason }
func (e *InvalidTransitionError) Code() string   { return CodeInvalidTransition }
func (e *InvalidTransitionError) Detail() string { return e.Reason }

type RemoteRequestsDeniedError struct {
	Target string
	Reason string
}

func (e *RemoteRequestsDeniedError) Error() string  { return e.Reason }
func (e *RemoteRequestsDeniedError) Code() string   { return CodeRemoteRequestsDenied }
func (e *RemoteRequestsDeniedError) Detail() string { return e.Reason }

type DisplayUnavailableError struct{ Reason string }

func (e *DisplayUnavailableError) Error() string  { return e.Reason }
func (e *DisplayUnavailableError) Code() string   { return CodeDisplayUnavailable }
func (e *DisplayUnavailableError) Detail() string { return e.Reason }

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

type RuntimeError struct {
	Reason     string
	DetailText string
}

func (e *RuntimeError) Error() string { return e.Reason }
func (e *RuntimeError) Code() string  { return string(contract.Runtime) }
func (e *RuntimeError) Detail() string {
	if e.DetailText != "" {
		return e.DetailText
	}
	return e.Reason
}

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
