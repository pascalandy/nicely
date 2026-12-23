// Package client wraps GNU gzip behind typed requests, errors, and safe file publication.
package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound     contract.Code = "GZIP_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "GZIP_PERMISSION_DENIED"
	CodeInvalidArchive   contract.Code = "GZIP_INVALID_ARCHIVE"
	CodeEmptyOutput      contract.Code = "GZIP_EMPTY_OUTPUT"
	CodeOutputConflict   contract.Code = "GZIP_OUTPUT_CONFLICT"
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

// InvalidArchiveError reports malformed, truncated, or non-gzip input.
type InvalidArchiveError struct{ Path string }

func (e *InvalidArchiveError) Error() string { return fmt.Sprintf("invalid gzip archive: %s", e.Path) }

// EmptyOutputError reports a valid archive whose decompressed output is empty,
// which platform.FileOutput does not publish.
type EmptyOutputError struct{ Path string }

func (e *EmptyOutputError) Error() string {
	return fmt.Sprintf("empty decompressed output: %s", e.Path)
}

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return fmt.Sprintf("output exists: %s", e.Path) }

// OutputConflictError reports that an authorized replacement target changed mid-run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return fmt.Sprintf("output conflict: %s", e.Path) }

// AppleGzipError reports that the discovered gzip binary is stock macOS Apple gzip.
type AppleGzipError struct{}

func (e *AppleGzipError) Error() string { return "apple gzip is not supported" }

// UsageError reports an invalid argument or path before running gzip.
type UsageError struct {
	HintKey string
	MsgKey  string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected or unmapped gzip failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "gzip runtime error"
	}
	return e.Err.Error()
}

// stderrRules maps observed GNU gzip 1.15 stderr diagnostics (intake.toml fact 4) to typed errors.
var stderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	{"not in gzip format", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"unexpected end of file", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"invalid compressed data", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"crc error", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"length error", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"unknown suffix", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"encrypted", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"has more than one entry", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"no such file or directory", func(p string) error { return &FileNotFoundError{Path: p} }},
	{"permission denied", func(p string) error { return &PermissionDeniedError{Path: p} }},
}

func mapStderr(path string, stderr []byte) error {
	msg := string(stderr)
	if path != "" {
		for _, token := range []string{"gzip: " + path + ": ", path + ": ", path} {
			msg = strings.ReplaceAll(msg, token, "")
		}
	}
	lower := strings.ToLower(msg)
	for _, rule := range stderrRules {
		if strings.Contains(lower, rule.pattern) {
			return rule.build(path)
		}
	}
	return &RuntimeError{}
}
