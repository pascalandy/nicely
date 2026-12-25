package client

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeOutputConflict contract.Code = "MKVTOOLNIX_OUTPUT_CONFLICT"
	CodeNotRecognized  contract.Code = "MKVTOOLNIX_NOT_RECOGNIZED"
	CodeDamagedInput   contract.Code = "MKVTOOLNIX_DAMAGED_INPUT"
	CodeNoContent      contract.Code = "MKVTOOLNIX_NO_CONTENT"
	CodeTrackNotFound  contract.Code = "MKVTOOLNIX_TRACK_NOT_FOUND"
	CodeIncompatible   contract.Code = "MKVTOOLNIX_INCOMPATIBLE"
	CodeFileReference  contract.Code = "MKVTOOLNIX_FILE_REFERENCE"
	CodeNotice         contract.Code = "MKVTOOLNIX_NOTICE"
)

var (
	// errShape reports an output of mkvmerge that is cut short, or that lacks what the call asked.
	errShape = errors.New("unexpected output of mkvmerge")
	// errFailed reports an end of mkvmerge that no row explains.
	errFailed = errors.New("mkvmerge failed")
	// errChanged reports an output that another program wrote during the work.
	errChanged = errors.New("the output changed")
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// InvalidError reports a refused option, path, or file of settings. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// RefusedError reports an input that cannot give the result. Code names the cause, and Hint ends a catalog ID.
type RefusedError struct {
	Code               contract.Code
	Hint, Path, Detail string
}

func (e *RefusedError) Error() string { return string(e.Code) + ": " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that another program changed during the publication.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

func refused(code contract.Code, hint, path, format string, args ...any) error {
	return &RefusedError{code, hint, path, fmt.Sprintf(format, args...)}
}

// failureRows holds the error lines of sources/mkvmerge-merge-runs.txt and sources/mkvmerge-option-runs.txt.
// An empty code means an invalid argument or file of settings.
var failureRows = []struct {
	line *regexp.Regexp
	code contract.Code
	hint string
}{
	{regexp.MustCompile(`^The file '.*' could not be opened for reading`), "", "input"},
	{regexp.MustCompile(`^The type of file '.*' could not be recognized`), CodeNotRecognized, "not-recognized"},
	// This line stands in sources/mkvmerge-header-runs.txt.
	{regexp.MustCompile(`^The demultiplexer for the file '.*' failed to initialize`), CodeDamagedInput, "damaged"},
	// The next line and the one about splitting stand in sources/mkvmerge-damage-runs.txt.
	{regexp.MustCompile(`^Quicktime/MP4 reader: `), CodeDamagedInput, "damaged"},
	{regexp.MustCompile(`^The track ID \d+ from the file '.*' cannot be split`), CodeIncompatible, "split-codec"},
	{regexp.MustCompile(`^The codec type '.*' cannot be used in a WebM compliant file`), CodeIncompatible, "webm"},
	{regexp.MustCompile(`^The track number \d+ from the file '.*' cannot be appended to`), CodeIncompatible, "append"},
	{regexp.MustCompile(`^(Unknown chapter file format in '|The XML chapter file ')`), "", "chapters"},
	{regexp.MustCompile(`^The XML tag file '`), "", "tags"},
	{regexp.MustCompile(`^The timestamp file '`), "", "timestamps"},
	{regexp.MustCompile(`^'.*' is not a valid IETF BCP 47/RFC 5646 language tag`), "", "language"},
}

// mapFailure gives the typed error of an error line of mkvmerge.
func mapFailure(line, input string) error {
	for _, row := range failureRows {
		switch {
		case !row.line.MatchString(line):
		case row.code == "":
			return invalid(row.hint, "%s", line)
		default:
			return refused(row.code, row.hint, input, "%s", line)
		}
	}
	return errFailed
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged), errors.Is(err, errChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}
