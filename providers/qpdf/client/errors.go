package client

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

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
	Reason   string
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

type exitMode uint8

const (
	modeNormal exitMode = iota
	modeCheck
	modeIsEncrypted
	modeRequiresPassword
)

type rawResult struct {
	exit         int
	stdout       []byte
	stderr       []byte
	passwordArgs bool
}

var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
	checkOnly bool
}{
	// intake.toml: missing-file experiment.
	{func(s string) bool { return strings.Contains(s, "No such file or directory") }, func(s string) error { return &FileNotFoundError{Reason: s} }, false},
	// intake.toml: wrong-password experiment.
	{func(s string) bool { return strings.Contains(s, "invalid password") }, func(s string) error { return &InvalidPasswordError{s} }, false},
	// intake.toml: damaged-file experiment.
	{func(s string) bool { return strings.Contains(s, "unable to find trailer dictionary") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: bad-header.pdf with --suppress-recovery.
	{func(s string) bool { return strings.Contains(s, "can't find PDF header") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: damaged-xref.pdf with --suppress-recovery.
	{func(s string) bool { return strings.Contains(s, "can't find startxref") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: xref-stream.pdf with --ignore-xref-streams.
	{func(s string) bool { return strings.Contains(s, "xref not found") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: damaged-file experiment.
	{func(s string) bool { return strings.Contains(s, "file is damaged") }, func(s string) error { return &InvalidPDFError{s} }, false},
	// intake.toml: missing attachment experiment.
	{func(s string) bool { return strings.Contains(s, "attachment ") && strings.Contains(s, " not found") }, func(s string) error { return &AttachmentNotFoundError{s} }, false},
	// intake.toml: invalid JSON experiment.
	{func(s string) bool { return strings.Contains(s, "errors found in JSON") }, func(s string) error { return &InvalidJSONError{s} }, false},
	// intake.toml: weak crypto experiment.
	{func(s string) bool { return strings.Contains(s, "refusing to write a file with weak crypto") }, func(s string) error { return &WeakCryptoRefusedError{s} }, false},
	// intake.toml: numeric range experiment.
	{func(s string) bool { return strings.Contains(s, "parsing numeric range") }, stderrUsage, false},
	// intake.toml: numeric range experiment.
	{func(s string) bool { return strings.Contains(s, "out of range") }, stderrUsage, false},
	// intake.toml: rotate experiment.
	{func(s string) bool { return strings.Contains(s, "invalid parameter") }, stderrUsage, false},
	// intake.toml: --not-a-qpdf-flag on blank.pdf.
	{func(s string) bool { return strings.Contains(s, "unrecognized argument") }, stderrUsage, false},
	// intake.toml: 256-bit encryption with an empty owner password.
	{func(s string) bool { return strings.Contains(s, "must also give the --allow-insecure option") }, insecureOwnerPassword, false},
	// intake.toml: invalid key length experiment.
	{func(s string) bool { return strings.Contains(s, "must be given as") }, stderrUsage, false},
	// intake.toml: identical input and output experiment.
	{func(s string) bool { return strings.Contains(s, "input file and output file are the same") }, stderrUsage, false},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return strings.Contains(s, "qpdf: errors detected") }, func(s string) error { return &CheckFailedError{s} }, true},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: ") }, func(s string) error { return &CheckFailedError{s} }, true},
}

var probeAllowedStderr = []string{
	// intake.toml: multiline password-file probe. See TestLiveInspectPassword.
	"qpdf: WARNING: all but the first line of the password file are ignored\n",
}

func insecureOwnerPassword(detail string) error {
	return &UsageError{Name: "owner-password-file", Reason: detail, HintKey: "insecure_owner"}
}

func stderrUsage(detail string) error {
	return &UsageError{Reason: detail}
}

func mapExit(mode exitMode, raw rawResult) ([]string, error) {
	probe := mode == modeIsEncrypted || mode == modeRequiresPassword
	stderr := string(raw.stderr)
	if probe {
		for _, permitted := range probeAllowedStderr {
			stderr, _ = strings.CutPrefix(stderr, permitted)
		}
	}
	switch raw.exit {
	case 0:
		return nil, nil
	case 2:
		if probe && stderr == "" {
			return nil, nil
		}
		for _, pattern := range stderrPatterns {
			if pattern.checkOnly && mode != modeCheck {
				continue
			}
			diagnostic := stderr
			if pattern.checkOnly {
				diagnostic += "\n" + string(raw.stdout)
			}
			for line := range strings.SplitSeq(diagnostic, "\n") {
				if !pattern.match(line) {
					continue
				}
				detail := strings.TrimSpace(stderr)
				if detail == "" {
					detail = strings.TrimSpace(line)
				}
				if raw.passwordArgs {
					return nil, pattern.makeError("qpdf reported an error")
				}
				return nil, pattern.makeError(detail)
			}
		}
	case 3:
		if !probe {
			warnings := textLines(stderr)
			if mode == modeCheck {
				warnings = slices.DeleteFunc(warnings, func(line string) bool {
					_, measurement := strings.CutPrefix(line, memoryUsagePrefix)
					return measurement
				})
			}
			if raw.passwordArgs || len(warnings) == 0 {
				warnings = []string{"qpdf reported warnings"}
			}
			return warnings, nil
		}
		if mode == modeRequiresPassword && stderr == "" {
			return nil, nil
		}
	}
	return nil, &RuntimeError{Reason: fmt.Sprintf("qpdf exited with status %d", raw.exit)}
}

func textLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
