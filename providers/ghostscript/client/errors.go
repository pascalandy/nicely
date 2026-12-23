// Package client wraps Ghostscript (gs) behind typed requests, errors, and safe file publication.
package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider. The manifest declares each one with its exit.
const (
	CodeFileNotFound     contract.Code = "GHOSTSCRIPT_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "GHOSTSCRIPT_PERMISSION_DENIED"
	CodeInputInvalid     contract.Code = "GHOSTSCRIPT_INPUT_INVALID"
	CodePageOutOfRange   contract.Code = "GHOSTSCRIPT_PAGE_OUT_OF_RANGE"
	CodeOutputUnwritable contract.Code = "GHOSTSCRIPT_OUTPUT_UNWRITABLE"
	CodeOutputInvalid    contract.Code = "GHOSTSCRIPT_OUTPUT_INVALID"
	CodeEmptyOutput      contract.Code = "GHOSTSCRIPT_EMPTY_OUTPUT"
	CodeOutputConflict   contract.Code = "GHOSTSCRIPT_OUTPUT_CONFLICT"
)

// clientError marks every typed error of this package, so one errors.As finds them all.
type clientError interface{ isClientError() }

// WrapOutcomeError carries a prebuilt SDK outcome (such as PREREQ_MISSING or signal cancellation).
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string  { return "wrapped program outcome" }
func (e *WrapOutcomeError) isClientError() {}

// FileNotFoundError reports a missing local input file.
type FileNotFoundError struct{ Path string }

func (e *FileNotFoundError) Error() string  { return fmt.Sprintf("missing file: %s", e.Path) }
func (e *FileNotFoundError) isClientError() {}

// PermissionDeniedError reports an unreadable input or an unwritable folder.
type PermissionDeniedError struct{ Path string }

func (e *PermissionDeniedError) Error() string  { return fmt.Sprintf("permission denied: %s", e.Path) }
func (e *PermissionDeniedError) isClientError() {}

// InputInvalidError reports a file that is neither PDF nor PostScript, or that Ghostscript cannot initialise.
type InputInvalidError struct{ Path string }

func (e *InputInvalidError) Error() string  { return fmt.Sprintf("invalid document: %s", e.Path) }
func (e *InputInvalidError) isClientError() {}

// PageOutOfRangeError reports a page number past the last page of the document.
type PageOutOfRangeError struct {
	Path string
	Page int
}

func (e *PageOutOfRangeError) Error() string {
	return fmt.Sprintf("page %d is past the end: %s", e.Page, e.Path)
}
func (e *PageOutOfRangeError) isClientError() {}

// OutputUnwritableError reports an output that Ghostscript could not open for writing.
type OutputUnwritableError struct{ Path string }

func (e *OutputUnwritableError) Error() string  { return fmt.Sprintf("cannot write output: %s", e.Path) }
func (e *OutputUnwritableError) isClientError() {}

// OutputInvalidError reports an output file that fails its format check, such as a truncated image.
// platform.FileOutput does not publish it.
type OutputInvalidError struct {
	Path   string
	Detail string
}

func (e *OutputInvalidError) Error() string {
	return fmt.Sprintf("invalid output %s: %s", e.Path, e.Detail)
}
func (e *OutputInvalidError) isClientError() {}

// EmptyOutputError reports a successful run that wrote no text, which platform.FileOutput does not publish.
type EmptyOutputError struct{ Path string }

func (e *EmptyOutputError) Error() string  { return fmt.Sprintf("empty text output: %s", e.Path) }
func (e *EmptyOutputError) isClientError() {}

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string  { return fmt.Sprintf("output exists: %s", e.Path) }
func (e *OverwriteRequiredError) isClientError() {}

// OutputConflictError reports that an authorized replacement target changed during the run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string  { return fmt.Sprintf("output conflict: %s", e.Path) }
func (e *OutputConflictError) isClientError() {}

// UsageError reports an invalid argument or path before Ghostscript runs.
type UsageError struct {
	HintKey string
	MsgKey  string
	Flag    string
	Value   string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string  { return e.Detail }
func (e *UsageError) isClientError() {}

// RuntimeError reports an unexpected or unmapped Ghostscript failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "ghostscript runtime error"
	}
	return e.Err.Error()
}
func (e *RuntimeError) isClientError() {}

// gsRule maps one diagnostic of Ghostscript 10.08.0 to a typed error. Sources: sources/gs-experiments.txt.
type gsRule struct {
	pattern string
	build   func(path string, page int) error
}

// gsRules lists the diagnostics in the order they are checked. gs prints them on stdout, and some with exit 0.
// A damaged file also reports zero pages with -dFirstPage (intake.toml, corrupt.pdf experiment).
// So the damage rules come before the page rule.
// The damage is the cause, and the page count is only its effect.
var gsRules = []gsRule{
	{"Couldn't initialise file", func(p string, _ int) error { return &InputInvalidError{Path: p} }},
	{"Error: /stackunderflow", func(p string, _ int) error { return &InputInvalidError{Path: p} }},
	{"Error: /syntaxerror", func(p string, _ int) error { return &InputInvalidError{Path: p} }},
	{"Error: /invalidfileaccess", func(p string, _ int) error { return &InputInvalidError{Path: p} }},
	{"Error: /undefinedfilename", func(p string, _ int) error { return &FileNotFoundError{Path: p} }},
	{"Requested FirstPage is greater than the number of pages", func(p string, page int) error { return &PageOutOfRangeError{Path: p, Page: page} }},
	{"Could not open the file", func(p string, _ int) error { return &OutputUnwritableError{Path: p} }},
}

// mapOutput reads the diagnostics of one run. A matched pattern gives its typed error, even after exit 0.
// An unmatched Error: line gives RUNTIME, because the page may be missing from the output.
func mapOutput(input string, page int, stdout, stderr []byte) error {
	text := string(stdout) + "\n" + string(stderr)
	for _, rule := range gsRules {
		if strings.Contains(text, rule.pattern) {
			return rule.build(input, page)
		}
	}
	if strings.Contains(text, "Error:") || strings.Contains(text, "Unrecoverable error") {
		return &RuntimeError{Err: fmt.Errorf("unmatched ghostscript diagnostic")}
	}
	return nil
}
