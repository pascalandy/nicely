package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeNotRecognized   contract.Code = "MEDIAINFO_NOT_RECOGNIZED"
	CodeNoContent       contract.Code = "MEDIAINFO_NO_CONTENT"
	CodeProgramNotFound contract.Code = "MEDIAINFO_PROGRAM_NOT_FOUND"
	CodeRemoteReference contract.Code = "MEDIAINFO_REMOTE_REFERENCE"
	CodeOutputConflict  contract.Code = "MEDIAINFO_OUTPUT_CONFLICT"
)

// errShape reports an output of mediainfo that is cut short or that has another shape.
var errShape = errors.New("unexpected output of mediainfo")

// errChanged reports an output that another program wrote during the work.
var errChanged = errors.New("the output changed")

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// NotRecognizedError reports a file whose format mediainfo does not know.
type NotRecognizedError struct{ Path string }

func (e *NotRecognizedError) Error() string { return "unknown media format: " + e.Path }

// NoContentError reports a media file without the asked content. Hint ends a catalog ID.
type NoContentError struct{ Path, Hint string }

func (e *NoContentError) Error() string { return "no such content: " + e.Path }

// ProgramError reports a transport stream without the asked program.
type ProgramError struct {
	Path    string
	Program int
	Known   []int
}

func (e *ProgramError) Error() string { return fmt.Sprintf("no program %d: %s", e.Program, e.Path) }

// RemoteError reports a file that names an address which mediainfo would open.
type RemoteError struct{ Path string }

func (e *RemoteError) Error() string { return "remote reference: " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that another program changed during the publication.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// stderrRows holds the starts of lines in sources/mediainfo-inspect-runs.txt, each with exit 1.
var stderrRows = []struct{ start, detail string }{
	{"E: File not found: ", "the file is gone"},
	{"E: File can not be opened: ", "the file cannot be opened"},
}

func mapExit(ended wrap.Ended) error {
	if ended.Exit == 0 {
		return nil
	}
	for _, row := range stderrRows {
		if ended.Exit == 1 && strings.HasPrefix(string(ended.Stderr), row.start) {
			return invalid("input", "%s", row.detail)
		}
	}
	return errors.New("mediainfo failed")
}

// blockedReferences counts the addresses that the proxy variables stopped.
// The line stands in sources/mediainfo-files-runs.txt.
func blockedReferences(stderr []byte) int {
	return strings.Count(string(stderr), "Unsupported proxy scheme for 'blocked://")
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
