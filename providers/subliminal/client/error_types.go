package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeInvalidLanguage   = "SUBLIMINAL_INVALID_LANGUAGE"
	CodeInvalidEncoding   = "SUBLIMINAL_INVALID_ENCODING"
	CodeConfigInvalid     = "SUBLIMINAL_CONFIG_INVALID"
	CodeDirectoryNotFound = "SUBLIMINAL_DIRECTORY_NOT_FOUND"
	CodeVideoError        = "SUBLIMINAL_VIDEO_ERROR"
	CodeProviderFailed    = "SUBLIMINAL_PROVIDER_FAILED"
	WarnProviderWarning   = "SUBLIMINAL_PROVIDER_WARNING"
	WarnConfigWarning     = "SUBLIMINAL_CONFIG_WARNING"
)

type InvalidLanguageError struct {
	Language string
	Reason   string
	Outside  string
}

func (e *InvalidLanguageError) Error() string  { return e.Reason }
func (e *InvalidLanguageError) Code() string   { return CodeInvalidLanguage }
func (e *InvalidLanguageError) Detail() string { return e.Reason }

type InvalidEncodingError struct {
	Encoding string
	Reason   string
	Outside  string
}

func (e *InvalidEncodingError) Error() string  { return e.Reason }
func (e *InvalidEncodingError) Code() string   { return CodeInvalidEncoding }
func (e *InvalidEncodingError) Detail() string { return e.Reason }

type ConfigInvalidError struct {
	Path       string
	MsgKey     string
	Key        string
	Reason     string
	Outside    string
	OutsideErr error
}

func (e *ConfigInvalidError) Error() string  { return e.Reason }
func (e *ConfigInvalidError) Code() string   { return CodeConfigInvalid }
func (e *ConfigInvalidError) Detail() string { return e.Reason }

type DirectoryNotFoundError struct {
	Path    string
	Reason  string
	Outside string
}

func (e *DirectoryNotFoundError) Error() string  { return e.Reason }
func (e *DirectoryNotFoundError) Code() string   { return CodeDirectoryNotFound }
func (e *DirectoryNotFoundError) Detail() string { return e.Reason }

type VideoError struct {
	Path   string
	Reason string
}

func (e *VideoError) Error() string  { return e.Reason }
func (e *VideoError) Code() string   { return CodeVideoError }
func (e *VideoError) Detail() string { return e.Reason }

type ProviderFailedError struct {
	Providers []string
	Reason    string
}

func (e *ProviderFailedError) Error() string  { return e.Reason }
func (e *ProviderFailedError) Code() string   { return CodeProviderFailed }
func (e *ProviderFailedError) Detail() string { return e.Reason }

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
	MsgKey   string
	ExitCode int
	Reason   string
	Outside  string
}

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
