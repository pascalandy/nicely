package client

import (
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeUnreadable contract.Code = "CHROMAPRINT_AUDIO_UNREADABLE"
	CodeTooShort   contract.Code = "CHROMAPRINT_AUDIO_TOO_SHORT"
	CodeDamaged    contract.Code = "CHROMAPRINT_AUDIO_DAMAGED"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// UsageError reports a refused option or path. Hint ends a catalog ID.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// UnreadableError reports a file without audio that fpcalc can read.
type UnreadableError struct{ Path string }

func (e *UnreadableError) Error() string { return "no readable audio: " + e.Path }

// TooShortError reports audio, or a part of it, that is too short for a fingerprint.
type TooShortError struct{ Path string }

func (e *TooShortError) Error() string { return "too short: " + e.Path }

// DamagedError reports a file that fpcalc reads only in part.
type DamagedError struct{ Path string }

func (e *DamagedError) Error() string { return "damaged audio: " + e.Path }

type cause int

const (
	gone cause = iota
	unreadable
	short
	damaged
)

// stderrRows holds the starts of the error lines of fpcalc. The first match wins.
// sources/fpcalc-experiments.txt holds each one, except the codec, which intake.toml cites from the program itself.
var stderrRows = []struct {
	start string
	cause cause
}{
	{"ERROR: Error reading from the audio source", damaged},
	{"ERROR: Error decoding the audio source", damaged},
	{"ERROR: Could not open the input file (No such file", gone},
	{"ERROR: Could not open the input file (Permission denied", gone},
	{"ERROR: Could not open the input file", unreadable},
	{"ERROR: Could not find any audio stream in the file", unreadable},
	{"ERROR: Could not open the codec", unreadable},
	{"ERROR: Could not create an audio converter instance", unreadable},
	{"ERROR: Not enough audio data", short},
	{"ERROR: Empty fingerprint", short},
}

// mapExit reads exit 2, which means no result, and exit 3, which means a result of damaged audio.
// It also reads the error line that can come with exit 0. broken means damaged audio that the caller allows.
func mapExit(path string, ended wrap.Ended, allowDamaged bool) (broken bool, err error) {
	line := "\n" + string(ended.Stderr)
	if ended.Exit == 0 && !strings.Contains(line, "\nERROR: ") {
		return false, nil
	}
	if ended.Exit != 0 && ended.Exit != 2 && ended.Exit != 3 {
		return false, &WrapError{ended.Failed()}
	}
	for _, row := range stderrRows {
		if !strings.Contains(line, "\n"+row.start) {
			continue
		}
		switch row.cause {
		case gone:
			return false, &UsageError{"input", "the file is gone or closed: " + path}
		case unreadable:
			return false, &UnreadableError{path}
		case short:
			return false, &TooShortError{path}
		case damaged:
			if allowDamaged && ended.Exit != 2 {
				return true, nil
			}
			return false, &DamagedError{path}
		}
	}
	return false, errors.New("fpcalc failed")
}
