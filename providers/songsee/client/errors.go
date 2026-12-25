package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid      contract.Code = "SONGSEE_INPUT_INVALID"
	CodeFormatUnsupported contract.Code = "SONGSEE_FORMAT_UNSUPPORTED"
	CodeOutputConflict    contract.Code = "SONGSEE_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// UsageError reports a refused option or path. Hint ends a catalog ID.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// AudioError reports a WAV or MP3 file that cannot be drawn whole. Cause ends a catalog ID.
type AudioError struct{ Path, Cause string }

func (e *AudioError) Error() string { return "bad audio: " + e.Path }

// FormatError reports audio that songsee does not decode itself.
type FormatError struct{ Path string }

func (e *FormatError) Error() string { return "unsupported audio: " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func usage(hint, format string, args ...any) error {
	return &UsageError{hint, fmt.Sprintf(format, args...)}
}

// audioErrors holds the start of each message of sources/songsee-experiments.txt that blames the audio.
// The intake cites the source of the MPEG version and layer messages. The first match wins.
var audioErrors = []struct{ start, cause string }{
	{"unsupported audio format; ", ""},
	{"wav: unsupported ", ""},
	{"mp3: free bitrate format is not supported", ""},
	{"mp3: MPEG version 2.5 is not supported", ""},
	{"mp3: only layer3 ", ""},
	{"wav: truncated ", "truncated"},
	{"wav: ", "damaged"},
	{"mp3: ", "damaged"},
	{"EOF", "damaged"},
	{"unexpected EOF", "damaged"},
	{"no samples decoded", "empty"},
	{"non-finite loudness sample", "samples"},
}

// mapStderr reads the last line, because the lines of --verbose come first.
func mapStderr(path string, stderr []byte) error {
	lines := strings.Split(strings.TrimSpace(string(stderr)), "\n")
	message, found := strings.CutPrefix(lines[len(lines)-1], "songsee: ")
	for _, row := range audioErrors {
		if !found || !strings.HasPrefix(message, row.start) {
			continue
		}
		if row.cause == "" {
			return &FormatError{path}
		}
		return &AudioError{path, row.cause}
	}
	return errors.New("songsee failed")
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
