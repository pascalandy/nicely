package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound       = "FFMPEG_FILE_NOT_FOUND"
	CodeInvalidMedia       = "FFMPEG_INVALID_MEDIA"
	CodeCodecNotFound      = "FFMPEG_CODEC_NOT_FOUND"
	CodeFormatNotFound     = "FFMPEG_FORMAT_NOT_FOUND"
	CodeFilterInvalid      = "FFMPEG_FILTER_INVALID"
	CodeStreamNotFound     = "FFMPEG_STREAM_NOT_FOUND"
	CodeMuxIncompatible    = "FFMPEG_MUX_INCOMPATIBLE"
	CodeHWAccelUnavailable = "FFMPEG_HWACCEL_UNAVAILABLE"
	CodeErrorRateExceeded  = "FFMPEG_ERROR_RATE_EXCEEDED"
	CodeDeviceUnsupported  = "FFMPEG_DEVICE_UNSUPPORTED"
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

type FilterInvalidError struct{ Reason string }

func (e *FilterInvalidError) Error() string  { return e.Reason }
func (e *FilterInvalidError) Code() string   { return CodeFilterInvalid }
func (e *FilterInvalidError) Detail() string { return e.Reason }

type StreamNotFoundError struct{ Reason string }

func (e *StreamNotFoundError) Error() string  { return e.Reason }
func (e *StreamNotFoundError) Code() string   { return CodeStreamNotFound }
func (e *StreamNotFoundError) Detail() string { return e.Reason }

type MuxIncompatibleError struct{ Reason string }

func (e *MuxIncompatibleError) Error() string  { return e.Reason }
func (e *MuxIncompatibleError) Code() string   { return CodeMuxIncompatible }
func (e *MuxIncompatibleError) Detail() string { return e.Reason }

type HWAccelUnavailableError struct{ Reason string }

func (e *HWAccelUnavailableError) Error() string  { return e.Reason }
func (e *HWAccelUnavailableError) Code() string   { return CodeHWAccelUnavailable }
func (e *HWAccelUnavailableError) Detail() string { return e.Reason }

type ErrorRateExceededError struct{ Reason string }

func (e *ErrorRateExceededError) Error() string  { return e.Reason }
func (e *ErrorRateExceededError) Code() string   { return CodeErrorRateExceeded }
func (e *ErrorRateExceededError) Detail() string { return e.Reason }

type DeviceUnsupportedError struct{ Reason string }

func (e *DeviceUnsupportedError) Error() string  { return e.Reason }
func (e *DeviceUnsupportedError) Code() string   { return CodeDeviceUnsupported }
func (e *DeviceUnsupportedError) Detail() string { return e.Reason }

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
