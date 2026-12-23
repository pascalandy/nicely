// Package client wraps XZ Utils operations behind typed requests, errors, and safe file publication.
package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeFileNotFound     contract.Code = "XZ_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "XZ_PERMISSION_DENIED"
	CodeInvalidArchive   contract.Code = "XZ_INVALID_ARCHIVE"
	CodeEmptyOutput      contract.Code = "XZ_EMPTY_OUTPUT"
	CodeOutputConflict   contract.Code = "XZ_OUTPUT_CONFLICT"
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

// InvalidArchiveError reports malformed, truncated, or non-xz archive input.
type InvalidArchiveError struct{ Path string }

func (e *InvalidArchiveError) Error() string { return fmt.Sprintf("invalid xz archive: %s", e.Path) }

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

// UsageError reports an invalid argument or path before running xz.
type UsageError struct {
	HintKey string
	MsgKey  string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected or unmapped xz failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "xz runtime error"
	}
	return e.Err.Error()
}

// archiveStderrRules maps observed XZ Utils 5.8.4 diagnostics (intake.toml) to typed errors.
var archiveStderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	{"file format not recognized", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"unexpected end of input", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"compressed data is corrupt", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"too small to be a valid .xz file", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"unsupported options", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"integrity check", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"no such file or directory", func(p string) error { return &FileNotFoundError{Path: p} }},
	{"permission denied", func(p string) error { return &PermissionDeniedError{Path: p} }},
}

func stripPathPrefix(msg, path string) string {
	if path == "" {
		return msg
	}
	arg := platform.FileArg(path)
	prefixes := []string{"xz: " + arg + ": ", "xz: " + path + ": ", arg + ": ", path + ": "}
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

func mapStderr(path string, stderr []byte, archiveErrors bool) error {
	lower := strings.ToLower(stripPathPrefix(string(stderr), path))
	if archiveErrors {
		for _, rule := range archiveStderrRules {
			if strings.Contains(lower, rule.pattern) {
				return rule.build(path)
			}
		}
		return &RuntimeError{}
	}
	if strings.Contains(lower, "no such file or directory") {
		return &FileNotFoundError{Path: path}
	}
	if strings.Contains(lower, "permission denied") {
		return &PermissionDeniedError{Path: path}
	}
	return &RuntimeError{}
}
