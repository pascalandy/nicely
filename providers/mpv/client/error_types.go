package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound    = "MPV_FILE_NOT_FOUND"
	CodeInvalidMedia    = "MPV_INVALID_MEDIA"
	CodeCodecNotFound   = "MPV_CODEC_NOT_FOUND"
	CodeFormatNotFound  = "MPV_FORMAT_NOT_FOUND"
	CodeNoVideo         = "MPV_NO_VIDEO"
	CodeNoAudio         = "MPV_NO_AUDIO"
	CodeOutputFailed    = "MPV_OUTPUT_FAILED"
	CodePartialPlayback = "MPV_PARTIAL_PLAYBACK"
	CodeIPCFailed       = "MPV_IPC_FAILED"
)

type FileNotFoundError struct {
	Path   string
	Reason string
}

func (e *FileNotFoundError) Error() string  { return e.Reason }
func (e *FileNotFoundError) Code() string   { return CodeFileNotFound }
func (e *FileNotFoundError) Detail() string { return e.Reason }

type InvalidMediaError struct{ Reason string }

func (e *InvalidMediaError) Error() string  { return e.Reason }
func (e *InvalidMediaError) Code() string   { return CodeInvalidMedia }
func (e *InvalidMediaError) Detail() string { return e.Reason }

type CodecNotFoundError struct{ Reason string }

func (e *CodecNotFoundError) Error() string  { return e.Reason }
func (e *CodecNotFoundError) Code() string   { return CodeCodecNotFound }
func (e *CodecNotFoundError) Detail() string { return e.Reason }

type FormatNotFoundError struct{ Reason string }

func (e *FormatNotFoundError) Error() string  { return e.Reason }
func (e *FormatNotFoundError) Code() string   { return CodeFormatNotFound }
func (e *FormatNotFoundError) Detail() string { return e.Reason }

type NoVideoError struct{ Reason string }

func (e *NoVideoError) Error() string  { return e.Reason }
func (e *NoVideoError) Code() string   { return CodeNoVideo }
func (e *NoVideoError) Detail() string { return e.Reason }

type NoAudioError struct{ Reason string }

func (e *NoAudioError) Error() string  { return e.Reason }
func (e *NoAudioError) Code() string   { return CodeNoAudio }
func (e *NoAudioError) Detail() string { return e.Reason }

type OutputFailedError struct{ Reason string }

func (e *OutputFailedError) Error() string  { return e.Reason }
func (e *OutputFailedError) Code() string   { return CodeOutputFailed }
func (e *OutputFailedError) Detail() string { return e.Reason }

type PartialPlaybackError struct{ Reason string }

func (e *PartialPlaybackError) Error() string  { return e.Reason }
func (e *PartialPlaybackError) Code() string   { return CodePartialPlayback }
func (e *PartialPlaybackError) Detail() string { return e.Reason }

type IPCFailedError struct{ Reason string }

func (e *IPCFailedError) Error() string  { return e.Reason }
func (e *IPCFailedError) Code() string   { return CodeIPCFailed }
func (e *IPCFailedError) Detail() string { return e.Reason }

type OverwriteConflictError struct {
	Path   string
	Reason string
}

func (e *OverwriteConflictError) Error() string  { return e.Reason }
func (e *OverwriteConflictError) Code() string   { return string(contract.ConfirmationRequired) }
func (e *OverwriteConflictError) Detail() string { return e.Reason }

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
