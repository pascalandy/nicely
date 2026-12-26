// Package client runs pdfcpu behind typed requests, typed errors, and safe publication.
package client

import (
	"errors"
	"io/fs"
	"regexp"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider.
const (
	CodeFileNotFound     contract.Code = "PDFCPU_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "PDFCPU_PERMISSION_DENIED"
	CodeInvalidPDF       contract.Code = "PDFCPU_INVALID_PDF"
	CodeUnsupported      contract.Code = "PDFCPU_UNSUPPORTED_PDF"
	CodeInvalidData      contract.Code = "PDFCPU_INVALID_DATA"
	CodeInvalidLayout    contract.Code = "PDFCPU_INVALID_LAYOUT"
	CodePageNotFound     contract.Code = "PDFCPU_PAGE_NOT_FOUND"
	CodePasswordRequired contract.Code = "PDFCPU_PASSWORD_REQUIRED"
	CodePasswordWrong    contract.Code = "PDFCPU_PASSWORD_WRONG"
	CodeNotEncrypted     contract.Code = "PDFCPU_NOT_ENCRYPTED"
	CodeEncrypted        contract.Code = "PDFCPU_ALREADY_ENCRYPTED"
	CodeNothingFound     contract.Code = "PDFCPU_NOTHING_FOUND"
	CodeItemNotFound     contract.Code = "PDFCPU_ITEM_NOT_FOUND"
	CodeItemExists       contract.Code = "PDFCPU_ITEM_EXISTS"
	CodeNetwork          contract.Code = "PDFCPU_NETWORK_RESOURCE"
	CodeSignature        contract.Code = "PDFCPU_SIGNATURE_INVALID"
	CodeOutputExists     contract.Code = "PDFCPU_OUTPUT_EXISTS"
	CodeOutputConflict   contract.Code = "PDFCPU_OUTPUT_CONFLICT"
)

// Error is a failure with a known code. Path names the file, the value, or the item that it is about.
// Hint is the last word of a catalog ID, for a usage error only.
type Error struct {
	Code contract.Code
	Path string
	Hint string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Path }

// OutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the wrapped program" }

func fail(code contract.Code, path string) error { return &Error{Code: code, Path: path} }

func usage(hint, value string) error {
	return &Error{Code: contract.UsageInvalid, Hint: hint, Path: value}
}

func broken(what string) error { return &Error{Code: contract.Runtime, Path: what} }

// failures maps the messages of pdfcpu 0.16.4, in the order that decides. The first match wins.
// Each pattern is a line of sources/pdfcpu-runs.txt or sources/pdfcpu-damage.txt, or of an experiment in intake.toml.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
}{
	{regexp.MustCompile(`please provide the correct password|please provide owner password and optional user password`), CodePasswordWrong},
	{regexp.MustCompile(`font \S+ not available: unknown font|Info dictionary: missing|PDF 2\.0 unsupported for this operation`), CodeUnsupported},
	{regexp.MustCompile(`this file is not encrypted`), CodeNotEncrypted},
	{regexp.MustCompile(`this file is encrypted`), CodeEncrypted},
	{regexp.MustCompile(`no bookmarks available|no form available|no watermarks found|no signatures present|no form fields affected|no (attachment|annotation|keyword|property) removed`), CodeNothingFound},
	{regexp.MustCompile(`missing optimization entry`), CodeItemNotFound},
	{regexp.MustCompile(`import bookmarks: existing bookmarks`), CodeItemExists},
	{regexp.MustCompile(`page \d+: page dict: page not found|invalid split page number sequence`), CodePageNotFound},
	{regexp.MustCompile(`invalid JSON encoding|validate JSON model: |import bookmarks: invalid bookmark|missing form data|invalid csv input file|image: unknown format|replacement dimensions |needs an image extension|property name "[^"]*" not allowed|decode image configuration: |image resources: `), CodeInvalidData},
	{regexp.MustCompile(`(unknown|ambiguous) parameter prefix|parse configuration: |parse box: |parse box list: |parse page boundaries: |validate page boundaries: |missing box configuration|parse arguments: |page format \S* ?is unsupported|must be a float value|invalid relative scale factor|is unsupported, please refer to "pdfcpu fonts list"|tile dimensions too big|strconv\.Parse`), CodeInvalidLayout},
	{regexp.MustCompile(`(?m)^illegal |^invalid (scale factor|color constant|page configuration string)|^unknown (position anchor|nUp orientation): |[Pp]lease (provide|specify) |^strconv\.Atoi: `), CodeInvalidLayout},
	{regexp.MustCompile(`no header version available|validation error|read context: |xref table: |content stream obj#\d+: `), CodeInvalidPDF},
}

func mapFailure(path string, r result) error {
	for _, f := range failures {
		if !f.pattern.MatchString(r.stderr) {
			continue
		}
		if f.code == CodePasswordWrong && !r.password {
			return fail(CodePasswordRequired, path)
		}
		return fail(f.code, path)
	}
	return broken("pdfcpu exit")
}

// recode replaces one code by another one that fits the call better.
func recode(err error, from, to contract.Code, path string) error {
	var own *Error
	if errors.As(err, &own) && own.Code == from {
		return fail(to, path)
	}
	return err
}

func outputError(path string, err error) error {
	var own *Error
	var outcome *OutcomeError
	switch {
	case errors.As(err, &own), errors.As(err, &outcome):
		return err
	case errors.Is(err, fs.ErrExist):
		return fail(contract.ConfirmationRequired, path)
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, path)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid), errors.Is(err, platform.ErrSamePath):
		return usage("output", path)
	}
	return broken(err.Error())
}

// outcomeOr keeps a signal, and replaces any other error.
func outcomeOr(err, other error) error {
	var outcome *OutcomeError
	if errors.As(err, &outcome) {
		return err
	}
	return other
}
