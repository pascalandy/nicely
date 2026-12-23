package client

import "github.com/pascalandy/nicely/sdk/contract"

const (
	CodeFileNotFound       = "QPDF_FILE_NOT_FOUND"
	CodeInvalidPassword    = "QPDF_INVALID_PASSWORD"
	CodeInvalidPDF         = "QPDF_INVALID_PDF"
	CodeAttachmentNotFound = "QPDF_ATTACHMENT_NOT_FOUND"
	CodeInvalidJSON        = "QPDF_INVALID_JSON"
	CodeWeakCryptoRefused  = "QPDF_WEAK_CRYPTO_REFUSED"
	CodeCheckFailed        = "QPDF_CHECK_FAILED"
	WarnQPDFWarnings       = "QPDF_WARNINGS"
)

type FileNotFoundError struct {
	Path   string
	Reason string
}

func (e *FileNotFoundError) Error() string  { return e.Reason }
func (e *FileNotFoundError) Code() string   { return CodeFileNotFound }
func (e *FileNotFoundError) Detail() string { return e.Reason }

type InvalidPasswordError struct{ Reason string }

func (e *InvalidPasswordError) Error() string  { return e.Reason }
func (e *InvalidPasswordError) Code() string   { return CodeInvalidPassword }
func (e *InvalidPasswordError) Detail() string { return e.Reason }

type InvalidPDFError struct{ Reason string }

func (e *InvalidPDFError) Error() string  { return e.Reason }
func (e *InvalidPDFError) Code() string   { return CodeInvalidPDF }
func (e *InvalidPDFError) Detail() string { return e.Reason }

type AttachmentNotFoundError struct{ Reason string }

func (e *AttachmentNotFoundError) Error() string  { return e.Reason }
func (e *AttachmentNotFoundError) Code() string   { return CodeAttachmentNotFound }
func (e *AttachmentNotFoundError) Detail() string { return e.Reason }

type InvalidJSONError struct{ Reason string }

func (e *InvalidJSONError) Error() string  { return e.Reason }
func (e *InvalidJSONError) Code() string   { return CodeInvalidJSON }
func (e *InvalidJSONError) Detail() string { return e.Reason }

type WeakCryptoRefusedError struct{ Reason string }

func (e *WeakCryptoRefusedError) Error() string  { return e.Reason }
func (e *WeakCryptoRefusedError) Code() string   { return CodeWeakCryptoRefused }
func (e *WeakCryptoRefusedError) Detail() string { return e.Reason }

type CheckFailedError struct{ Reason string }

func (e *CheckFailedError) Error() string  { return e.Reason }
func (e *CheckFailedError) Code() string   { return CodeCheckFailed }
func (e *CheckFailedError) Detail() string { return e.Reason }

type UsageError struct {
	Name     string
	MsgKey   string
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
