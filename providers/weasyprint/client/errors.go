package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid    contract.Code = "WEASYPRINT_INPUT_INVALID"
	CodeResourceMissing contract.Code = "WEASYPRINT_RESOURCE_MISSING"
	CodeResourceRemote  contract.Code = "WEASYPRINT_RESOURCE_REMOTE"
	CodeOutputConflict  contract.Code = "WEASYPRINT_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// PageError reports a page that weasyprint cannot print as asked. Cause ends a catalog ID.
type PageError struct{ Path, Cause string }

func (e *PageError) Error() string { return "bad page: " + e.Path }

// MissingError reports files of the page that the PDF file lacks.
type MissingError struct{ Count int }

func (e *MissingError) Error() string { return "files of the page are missing" }

// RemoteError reports web resources of the page, which never load.
type RemoteError struct{ Count int }

func (e *RemoteError) Error() string { return "the page names web resources" }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// pageErrors holds the stderr texts of sources/weasyprint-experiments.txt that blame the page.
var pageErrors = []struct{ text, cause string }{
	{"\nRecursionError: ", "deep"},
}

func mapStderr(input string, stderr []byte) error {
	for _, row := range pageErrors {
		if bytes.Contains(stderr, []byte(row.text)) {
			return &PageError{input, row.cause}
		}
	}
	return errors.New("weasyprint failed")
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

// Losses counts what weasyprint left out or could not follow with exit 0.
type Losses struct{ Missing, Remote, Accessibility, Warnings int }

// remote stands in the log line of a resource whose protocol --allowed-protocols refuses.
var remote = []byte(": URI uses disallowed protocol: ")

// lossLines holds the log lines of the same source that name a lost resource or a gap for accessibility.
// Each other line that starts with WARNING or ERROR counts as a warning.
var lossLines = []struct {
	start, within string
	add           func(*Losses)
}{
	{"ERROR: Failed to load stylesheet at ", "", addMissing},
	{"ERROR: Failed to load image at ", "", addMissing},
	{"ERROR: Failed to load attachment: ", "", addMissing},
	{"ERROR: Failed to load inline SVG: ", "", addMissing},
	{"ERROR: Failed to render SVG image ", "", addMissing},
	{"ERROR: Unsupported stylesheet type ", "", addMissing},
	{"WARNING: Font-face ", " cannot be loaded", addMissing},
	{`ERROR: Missing required "lang" attribute`, "", addAccessibility},
	{"ERROR: Image ", " has no required alt description", addAccessibility},
	{"ERROR: ", "", addWarning},
	{"WARNING: ", "", addWarning},
}

func addMissing(l *Losses)       { l.Missing++ }
func addAccessibility(l *Losses) { l.Accessibility++ }
func addWarning(l *Losses)       { l.Warnings++ }

func countLosses(log []byte) Losses {
	var l Losses
	for line := range bytes.Lines(log) {
		for _, row := range lossLines {
			if !bytes.HasPrefix(line, []byte(row.start)) || !bytes.Contains(line, []byte(row.within)) {
				continue
			}
			if bytes.HasPrefix(line, []byte("ERROR: Failed to load ")) && bytes.Contains(line, remote) {
				l.Remote++
			} else {
				row.add(&l)
			}
			break
		}
	}
	return l
}
