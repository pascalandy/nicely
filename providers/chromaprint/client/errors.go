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
func mapExit(path string, ended wrap.Ended, allowDamaged bool) error {
	if ended.Exit == 0 {
		return nil
	}
	if ended.Exit != 2 && ended.Exit != 3 {
		return &WrapError{ended.Failed()}
	}
	for _, row := range stderrRows {
		if row.cause == damaged && allowDamaged || !strings.Contains("\n"+string(ended.Stderr), "\n"+row.start) {
			continue
		}
		switch row.cause {
		case gone:
			return &UsageError{"input", "the file is gone or closed: " + path}
		case unreadable:
			return &UnreadableError{path}
		case short:
			return &TooShortError{path}
		case damaged:
			return &DamagedError{path}
		}
	}
	return errors.New("fpcalc failed")
}
