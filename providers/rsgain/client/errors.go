// Package client wraps rsgain 3.8 behind typed requests, errors, and verified publication.
package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider.
const (
	CodeFileNotFound      contract.Code = "RSGAIN_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "RSGAIN_PERMISSION_DENIED"
	CodeInvalidAudio      contract.Code = "RSGAIN_INVALID_AUDIO"
	CodeUnsupportedFormat contract.Code = "RSGAIN_UNSUPPORTED_FORMAT"
	CodeSilentAlbum       contract.Code = "RSGAIN_SILENT_ALBUM"
	CodeOutputConflict    contract.Code = "RSGAIN_OUTPUT_CONFLICT"
)

// OutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "wrapped program outcome" }

// FileError reports a problem of one path, with the own code that names it.
type FileError struct {
	Code contract.Code
	Path string
}

func (e *FileError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// OverwriteError reports a file that needs an authorization before its replacement.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Hint is the last part of a catalog ID.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// Causes that the readers of audio.go give for a file.
var (
	errDamaged     = errors.New("damaged audio")
	errUnsupported = errors.New("unsupported audio format")
)

// audioFailures holds the messages of rsgain for a file that it cannot read, as intake.toml cites them.
var audioFailures = [][]byte{
	[]byte("Could not open input"),
	[]byte("Could not find stream info"),
	[]byte("Could not find audio stream"),
	[]byte("Could not open codec"),
}

func unreadable(stderr []byte) bool {
	for _, message := range audioFailures {
		if bytes.Contains(stderr, message) {
			return true
		}
	}
	return false
}

// pathError maps a failure on an input or an output path. The hint names which one.
func pathError(path, hint string, err error) error {
	switch {
	case errors.Is(err, errDamaged):
		return &FileError{CodeInvalidAudio, path}
	case errors.Is(err, errUnsupported):
		return &FileError{CodeUnsupportedFormat, path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &FileError{CodeOutputConflict, path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	case errors.Is(err, fs.ErrNotExist):
		return &FileError{CodeFileNotFound, path}
	case errors.Is(err, fs.ErrPermission):
		return &FileError{CodePermissionDenied, path}
	case errors.Is(err, fs.ErrInvalid), errors.Is(err, platform.ErrSamePath):
		return &UsageError{hint, err.Error()}
	}
	return err
}
