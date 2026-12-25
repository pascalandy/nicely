package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeInputInvalid     contract.Code = "POPPLER_INPUT_INVALID"
	CodePasswordRequired contract.Code = "POPPLER_PASSWORD_REQUIRED"
	CodeNoText           contract.Code = "POPPLER_NO_TEXT"
	CodeOutputConflict   contract.Code = "POPPLER_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// DocumentError reports a file that is no whole PDF document.
type DocumentError struct{ Path string }

func (e *DocumentError) Error() string { return "bad PDF file: " + e.Path }

// PasswordError reports a file that opens only with a password.
type PasswordError struct{ Path string }

func (e *PasswordError) Error() string { return "locked PDF file: " + e.Path }

// NoTextError reports a selection without any word, such as a scanned page.
type NoTextError struct{ Path string }

func (e *NoTextError) Error() string { return "no text: " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that another program changed during the publication.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// stderrRows holds the starts of lines in sources/pdftotext-documents-runs.txt and sources/pdftotext-calls-runs.txt.
// "Invalid page count" stands in sources/pdftotext-spacing-runs.txt.
// "Couldn't read page catalog" and "last page (0)" stand in sources/pdftotext-damage-runs.txt.
// The first row that fits wins. A document without pages also gives the line of a wrong range.
var stderrRows = []struct {
	exit         int
	start, cause string
}{
	{1, "Command Line Error: Incorrect password", "password"},
	{1, "Syntax Error: Couldn't read xref table", "document"},
	{1, "Syntax Error: Document stream is empty", "document"},
	{1, "Syntax Error: Couldn't read page catalog", "document"},
	{99, "Syntax Error: Invalid page count", "document"},
	{99, "Command Line Error: Wrong page range given", "pages"},
	// pdftotext leaves the page out and goes on.
	{0, "Syntax Error: Kid object (page ", "document"},
}

// mapStderr gives the number of lines that a successful call wrote on stderr.
func mapStderr(input string, ended wrap.Ended) (int, error) {
	for _, row := range stderrRows {
		if ended.Exit != row.exit || !hasLine(string(ended.Stderr), row.start) {
			continue
		}
		switch row.cause {
		case "password":
			return 0, &PasswordError{input}
		case "pages":
			// Every range is wrong for a damaged document without pages.
			if bytes.Contains(ended.Stderr, []byte("after the last page (0)")) {
				return 0, &DocumentError{input}
			}
			return 0, invalid("pages", "the first page is after the end of the document")
		}
		return 0, &DocumentError{input}
	}
	if ended.Exit != 0 {
		return 0, errors.New("pdftotext failed")
	}
	return bytes.Count(ended.Stderr, []byte("\n")), nil
}

func hasLine(text, start string) bool {
	return strings.HasPrefix(text, start) || strings.Contains(text, "\n"+start)
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}
