// Package client wraps Zstandard CLI operations behind typed requests, errors, and safe file publication.
package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound     contract.Code = "ZSTD_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "ZSTD_PERMISSION_DENIED"
	CodeInvalidArchive   contract.Code = "ZSTD_INVALID_ARCHIVE"
	CodeEmptyOutput      contract.Code = "ZSTD_EMPTY_OUTPUT"
	CodeInvalidTraining  contract.Code = "ZSTD_INVALID_TRAINING"
	CodeOutputConflict   contract.Code = "ZSTD_OUTPUT_CONFLICT"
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

// InvalidArchiveError reports malformed, truncated, or non-zstd archive input.
type InvalidArchiveError struct{ Path string }

func (e *InvalidArchiveError) Error() string { return fmt.Sprintf("invalid zstd archive: %s", e.Path) }

// EmptyOutputError reports a valid archive whose decompressed output is empty,
// which platform.FileOutput does not publish.
type EmptyOutputError struct{ Path string }

func (e *EmptyOutputError) Error() string {
	return fmt.Sprintf("empty decompressed output: %s", e.Path)
}

// InvalidTrainingError reports sample sets rejected by zstd --train.
type InvalidTrainingError struct {
	MsgKey string
	Detail string
}

func (e *InvalidTrainingError) Error() string { return e.Detail }

// OverwriteRequiredError reports an occupied output path without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return fmt.Sprintf("output exists: %s", e.Path) }

// OutputConflictError reports that an authorized replacement target changed mid-run.
type OutputConflictError struct{ Path string }

func (e *OutputConflictError) Error() string { return fmt.Sprintf("output conflict: %s", e.Path) }

// UsageError reports an invalid argument or path before running zstd.
type UsageError struct {
	HintKey string
	MsgKey  string
	Detail  string
	Outside error
}

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports an unexpected or unmapped zstd failure.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string {
	if e.Err == nil {
		return "zstd runtime error"
	}
	return e.Err.Error()
}

// archiveStderrRules maps observed zstd 1.6.0 diagnostics (intake.toml) to typed errors.
var archiveStderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	{"unsupported format", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"not compressed by zstd", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"premature end", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"incomplete frame", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"decoding error", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"corruption detected", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"unknown frame descriptor", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"data corruption", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"could not read checksum", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"error while parsing", func(p string) error { return &InvalidArchiveError{Path: p} }},
	{"no such file or directory", func(p string) error { return &FileNotFoundError{Path: p} }},
	{"permission denied", func(p string) error { return &PermissionDeniedError{Path: p} }},
}

// trainStderrRules maps observed zstd --train failure diagnostics (intake.toml).
var trainStderrRules = []struct {
	pattern string
	msgKey  string
	detail  string
}{
	{"nb of samples too low", "training_too_few_samples", "not enough training samples"},
	{"training samples is", "training_unusable_samples", "not enough usable training samples"},
	{"failed to train", "training_failed", "zstd could not train a dictionary from the provided samples"},
	{"total size of samples is too small", "training_total_too_small", "total sample size is too small"},
}

func stripPathPrefix(msg, path string) string {
	if path == "" {
		return msg
	}
	// Strip only exact path references rather than filepath.Base, so filenames
	// matching diagnostic words (for example "end") cannot corrupt error matching.
	for _, token := range []string{
		"zstd: " + path + ": ",
		"File \"" + path + "\" ",
		path + " : ",
		path + ": ",
		path,
	} {
		msg = strings.ReplaceAll(msg, token, "")
	}
	return msg
}

func mapArchiveOutput(path string, stderr, stdout []byte) error {
	combined := stripPathPrefix(string(stderr)+"\n"+string(stdout), path)
	lower := strings.ToLower(combined)
	for _, rule := range archiveStderrRules {
		if strings.Contains(lower, rule.pattern) {
			return rule.build(path)
		}
	}
	return &RuntimeError{}
}

func mapTrainOutput(path string, stderr, stdout []byte) error {
	combined := stripPathPrefix(string(stderr)+"\n"+string(stdout), path)
	lower := strings.ToLower(combined)
	for _, rule := range trainStderrRules {
		if strings.Contains(lower, rule.pattern) {
			return &InvalidTrainingError{MsgKey: rule.msgKey, Detail: rule.detail}
		}
	}
	if strings.Contains(lower, "no such file or directory") {
		return &FileNotFoundError{Path: path}
	}
	if strings.Contains(lower, "permission denied") {
		return &PermissionDeniedError{Path: path}
	}
	return &RuntimeError{}
}

func mapGenericStderr(path string, stderr []byte) error {
	lower := strings.ToLower(stripPathPrefix(string(stderr), path))
	if strings.Contains(lower, "no such file or directory") {
		return &FileNotFoundError{Path: path}
	}
	if strings.Contains(lower, "permission denied") {
		return &PermissionDeniedError{Path: path}
	}
	return &RuntimeError{}
}
