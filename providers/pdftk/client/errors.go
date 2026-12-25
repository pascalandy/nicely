package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider.
const (
	CodeInputInvalid       contract.Code = "PDFTK_INPUT_INVALID"
	CodeEncryptionUnknown  contract.Code = "PDFTK_ENCRYPTION_UNKNOWN"
	CodePasswordRequired   contract.Code = "PDFTK_PASSWORD_REQUIRED"
	CodePasswordWrong      contract.Code = "PDFTK_PASSWORD_WRONG"
	CodeNoForm             contract.Code = "PDFTK_NO_FORM"
	CodeDataInvalid        contract.Code = "PDFTK_DATA_INVALID"
	CodeAttachmentConflict contract.Code = "PDFTK_ATTACHMENT_CONFLICT"
	CodeOutputExists       contract.Code = "PDFTK_OUTPUT_EXISTS"
	CodeOutputConflict     contract.Code = "PDFTK_OUTPUT_CONFLICT"
)

// OutcomeError carries an outcome that the SDK already decided, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the SDK" }

// CodeError reports a refusal with an own code. Detail names the file.
type CodeError struct {
	Code   contract.Code
	Detail string
}

func (e *CodeError) Error() string { return string(e.Code) + ": " + e.Detail }

// UsageError reports a refused option or path. Hint ends a catalog ID.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Hint + ": " + e.Detail }

// OverwriteError reports an occupied output that the caller did not allow to replace.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

// BrokenError reports a run of pdftk that the client cannot explain.
type BrokenError struct{ Detail string }

func (e *BrokenError) Error() string { return e.Detail }

// isCode reports a refusal with an own code.
func isCode(err error, code contract.Code) bool {
	var own *CodeError
	return errors.As(err, &own) && own.Code == code
}

func fail(code contract.Code, detail string) error { return &CodeError{code, detail} }
func usage(hint, detail string) error              { return &UsageError{hint, detail} }
func broken(detail string) error                   { return &BrokenError{detail} }

const ownerNotice = "has set an owner password (which is not required to handle this PDF)"

// failures holds the texts of sources/pdftk-experiments.txt that blame one file. The first row that fits wins.
var failures = []struct {
	text string
	code contract.Code
}{
	{"OWNER OR USER PASSWORD REQUIRED, but not given", CodePasswordRequired},
	{"OWNER OR USER PASSWORD REQUIRED, but incorrect", CodePasswordWrong},
	{"unknown.encryption.type", CodeEncryptionUnknown},
	{"Error: Failed to open input PDF file:", CodeInputInvalid},
	{"Error: Failed to open form data file:", CodeDataInvalid},
	{"Warning: input PDF is not an acroform", CodeNoForm},
	{"pdftk Warning: ", CodeDataInvalid},
	{"pdftk Error in UpdateInfo()", CodeDataInvalid},
}

const fontMissing = "Warning: could not find replacement font."

// check maps the end of a run. pdftk exits 0 or 3 when it leaves something out, so its messages count too.
func check(path string, r result) error {
	if r.exit == 0 && r.stderr == "" {
		return nil
	}
	if strings.Contains(r.stderr, fontMissing) {
		return usage("font", "--replacement-font")
	}
	for _, row := range failures {
		if strings.Contains(r.stderr, row.text) {
			return fail(row.code, path)
		}
	}
	if r.exit != 0 || strings.Contains(r.stderr, "Error: ") {
		return broken("pdftk failed")
	}
	return nil
}

func outputError(path string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, path)
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	}
	var bad *fs.PathError
	if errors.As(err, &bad) {
		return usage("output", path)
	}
	return err
}
