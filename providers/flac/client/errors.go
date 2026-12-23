// Package client wraps FLAC 1.5.0 operations behind typed requests, errors, and verified publication.
package client

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeFileNotFound     contract.Code = "FLAC_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "FLAC_PERMISSION_DENIED"
	CodeInvalidAudio     contract.Code = "FLAC_INVALID_AUDIO"
	CodeOutputConflict   contract.Code = "FLAC_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries a prebuilt SDK outcome (such as PREREQ_MISSING or signal cancellation).
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// FileNotFoundError reports a missing local input file.
type FileNotFoundError struct{ Path string }

func (e *FileNotFoundError) Error() string { return fmt.Sprintf("missing file: %s", e.Path) }

// PermissionDeniedError reports an unreadable input or unwritable directory.
type PermissionDeniedError struct{ Path string }

func (e *PermissionDeniedError) Error() string { return fmt.Sprintf("permission denied: %s", e.Path) }

// InvalidAudioError reports malformed, truncated, corrupted, or unsupported audio input.
type InvalidAudioError struct{ Path string }

func (e *InvalidAudioError) Error() string { return fmt.Sprintf("invalid audio file: %s", e.Path) }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return fmt.Sprintf("output exists: %s", e.Path) }

// OutputConflictError reports that an authorized replacement target changed mid-run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return fmt.Sprintf("output conflict: %s", e.Path) }

// UsageError reports an invalid argument or path before running flac.
type UsageError struct {
	HintKey string
	MsgKey  string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected or unmapped flac failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "flac runtime error"
	}
	return e.Err.Error()
}

// audioStderrRules maps observed FLAC 1.5.0 diagnostics (intake.toml) to typed errors.
var audioStderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	{"flac__stream_decoder_error_status_", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"error while decoding", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"error during decoding", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"not a flac file", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"for encoding a raw file you must specify", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"unexpected eof", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"'data' chunk has size of 0", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"unsupported compression", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"unsupported format", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"unknown total samples", func(p string) error { return &InvalidAudioError{Path: p} }},
	{"no such file or directory", func(p string) error { return &FileNotFoundError{Path: p} }},
	{"permission denied", func(p string) error { return &PermissionDeniedError{Path: p} }},
}

func stripPathPrefix(msg, path string) string {
	if path == "" {
		return msg
	}
	arg := platform.FileArg(path)
	base := filepath.Base(path)
	prefixes := []string{"flac: " + arg + ": ", "flac: " + path + ": ", arg + ": ", path + ": ", base + ": "}
	lines := strings.Split(msg, "\n")
	for i, line := range lines {
		for _, prefix := range prefixes {
			if after, ok := strings.CutPrefix(line, prefix); ok {
				lines[i] = after
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}

func mapStderr(path string, stderr []byte) error {
	lower := strings.ToLower(stripPathPrefix(string(stderr), path))
	for _, rule := range audioStderrRules {
		if strings.Contains(lower, rule.pattern) {
			return rule.build(path)
		}
	}
	return &RuntimeError{}
}
