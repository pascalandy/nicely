package client

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodeDeviceUnavailable contract.Code = "SCANIMAGE_DEVICE_UNAVAILABLE"
	CodeOptionInvalid     contract.Code = "SCANIMAGE_OPTION_INVALID"
	CodeNotReady          contract.Code = "SCANIMAGE_NOT_READY"
	CodeAccessDenied      contract.Code = "SCANIMAGE_ACCESS_DENIED"
	CodeOutputConflict    contract.Code = "SCANIMAGE_OUTPUT_CONFLICT"
	CodeBatchIncomplete   contract.Code = "SCANIMAGE_BATCH_INCOMPLETE"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// scanimage.error.<Reason> and scanimage.hint.<Reason>. Value is what it refuses.
type Error struct {
	Code          contract.Code
	Reason, Value string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

// OverwriteRequiredError lists the occupied outputs that the caller did not allow to replace.
type OverwriteRequiredError struct{ Paths []string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Paths[0] }

// IncompleteError reports a batch that saved Done pages before Cause stopped it.
type IncompleteError struct {
	Done  int
	Last  string
	Cause error
	// Gap reports that later pages can be saved, because the scan itself went on.
	Gap bool
}

func (e *IncompleteError) Error() string { return "incomplete batch: " + e.Cause.Error() }
func (e *IncompleteError) Unwrap() error { return e.Cause }

func invalid(reason, value string) error {
	return &Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

func runtimeError(detail string) error {
	return &Error{Code: contract.Runtime, Reason: "runtime", Value: detail}
}

type row struct {
	text   string
	code   contract.Code
	reason string
}

// statuses holds the words of SANE for each status, as sources/scanimage-experiments.txt shows them.
var statuses = []row{
	{"Device busy", CodeNotReady, "busy"},
	{"Document feeder jammed", CodeNotReady, "jammed"},
	{"Document feeder out of documents", CodeNotReady, "no_documents"},
	{"Scanner cover is open", CodeNotReady, "cover_open"},
	{"Access to resource has been denied", CodeAccessDenied, "access_denied"},
}

// refusals holds the start of each other message of the same source.
var refusals = []row{
	{"open of device ", CodeDeviceUnavailable, "device_unavailable"},
	{"setting of option --", CodeOptionInvalid, "option_invalid"},
	{"option --", CodeOptionInvalid, "option_invalid"},
	{"option '--", CodeOptionInvalid, "option_invalid"},
	{"unrecognized option ", CodeOptionInvalid, "option_invalid"},
	{"attempted to set ", CodeOptionInvalid, "option_invalid"},
	{"failed to set option --", CodeOptionInvalid, "option_invalid"},
}

// notes holds the start of each line that -v adds without a fault.
var notes = []string{"rounded value of ", "scanning image ", "acquiring ", "min/max graylevel value ", "read ", "ignored request to set "}

// withoutName removes the name of scanimage. getopt writes it with the path of the program.
func withoutName(text string) string {
	at := strings.Index(text, "scanimage: ")
	if at == 0 || at > 0 && text[0] == '/' && text[at-1] == '/' {
		return text[at+len("scanimage: "):]
	}
	return text
}

// messages returns the lines of stderr, without the name of scanimage.
func messages(stderr []byte) []string {
	var lines []string
	for line := range strings.Lines(strings.ToValidUTF8(string(stderr), "\uFFFD")) {
		if text := withoutName(strings.TrimSpace(line)); text != "" {
			lines = append(lines, text)
		}
	}
	return lines
}

// mapStderr turns a failed run into a typed error. device names the scanner of the call.
func mapStderr(stderr []byte, device string) error {
	last := "no message"
	for _, text := range messages(stderr) {
		if slices.ContainsFunc(notes, func(note string) bool { return strings.HasPrefix(text, note) }) {
			continue
		}
		last = text
		for _, s := range statuses {
			if strings.HasSuffix(strings.TrimSuffix(text, ")"), s.text) {
				return &Error{Code: s.code, Reason: s.reason, Value: device}
			}
		}
		for _, r := range refusals {
			if strings.HasPrefix(text, r.text) {
				value := text
				if r.code == CodeDeviceUnavailable {
					value = device
				}
				return &Error{Code: r.code, Reason: r.reason, Value: value}
			}
		}
	}
	return runtimeError(last)
}

func mapOutput(path string, err error) error {
	var typed *Error
	var wrapped *WrapError
	switch {
	case err == nil, errors.As(err, &typed), errors.As(err, &wrapped):
		return err
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{Code: CodeOutputConflict, Reason: "conflict", Value: path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{[]string{path}}
	case errors.Is(err, fs.ErrPermission):
		return invalid("output", path)
	}
	return runtimeError(err.Error())
}
