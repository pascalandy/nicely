// Package client runs opusenc, opusdec, and opusinfo through sdk/wrap, and checks what they read and write.
package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider.
const (
	CodeInputInvalid      contract.Code = "OPUSTOOLS_INPUT_INVALID"
	CodeFormatUnsupported contract.Code = "OPUSTOOLS_FORMAT_UNSUPPORTED"
	CodePictureInvalid    contract.Code = "OPUSTOOLS_PICTURE_INVALID"
	CodeOutputConflict    contract.Code = "OPUSTOOLS_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// UsageError reports a refused option or path. Hint ends a catalog ID.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// FileError reports a problem of one file. Hint ends a catalog ID.
type FileError struct {
	Code       contract.Code
	Path, Hint string
}

func (e *FileError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// OverwriteError reports an occupied output that the caller did not allow to replace.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

func usage(hint, format string, args ...any) error {
	return &UsageError{hint, fmt.Sprintf(format, args...)}
}

// Causes that the readers of the audio formats give.
var (
	errDamaged     = errors.New("damaged audio")
	errCut         = errors.New("cut audio")
	errEmpty       = errors.New("no samples")
	errNotFinite   = errors.New("samples that are not numbers")
	errUnsupported = errors.New("unsupported audio")
)

// errDrift reports an answer or a file of the programs that breaks their documented behavior.
var errDrift = errors.New("unknown result of opus-tools")

func mapAudio(path string, err error) error {
	for _, row := range []struct {
		cause error
		hint  string
	}{{errDamaged, "damaged"}, {errCut, "cut"}, {errEmpty, "empty"}, {errNotFinite, "not_finite"}} {
		if errors.Is(err, row.cause) {
			return &FileError{CodeInputInvalid, path, row.hint}
		}
	}
	return err
}

// stderrRows holds the messages of sources/opus-tools-messages.txt that blame a file.
// Exit 0 can follow the last two. The first row that fits wins.
var stderrRows = []struct {
	text string
	code contract.Code
	hint string
}{
	{"Error: cannot open file: ", CodePictureInvalid, "picture"},
	{"Error: invalid picture file: ", CodePictureInvalid, "picture"},
	{"Error: invalid icon file ", CodePictureInvalid, "icon"},
	{"ERROR: Could not open FLAC stream.", CodeInputInvalid, "damaged"},
	{"Error: unsupported input file: ", CodeFormatUnsupported, "encode"},
	{"Failed to open '", CodeInputInvalid, "damaged"},
	{"Warning: Hole in data.", CodeInputInvalid, "damaged"},
	{"Decoding error.", CodeInputInvalid, "damaged"},
}

// mapStderr gives nil when no line blames a file. A picture error names the picture after the message.
func mapStderr(input string, stderr []byte) error {
	for line := range strings.Lines(string(stderr)) {
		for _, row := range stderrRows {
			if !strings.HasPrefix(line, row.text) {
				continue
			}
			path := input
			if row.code == CodePictureInvalid {
				_, path, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "Error: "), ": ")
			}
			return &FileError{row.code, path, row.hint}
		}
	}
	return nil
}

// notes gives the other messages, such as speakers that the program cannot place. A line without a known start continues the one before it.
func notes(stderr []byte) (list []string) {
	for line := range strings.Lines(string(stderr)) {
		line = strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, line))
		switch {
		case line == "", strings.HasPrefix(line, "Skipping chunk of type "):
		case len(list) == 0, strings.HasPrefix(strings.ToUpper(line), "WARNING: "), strings.HasPrefix(line, "Notice: "):
			list = append(list, line)
		default:
			list[len(list)-1] += " " + line
		}
	}
	return list
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &FileError{CodeOutputConflict, path, "conflict"}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	}
	return err
}
