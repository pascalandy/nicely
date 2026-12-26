// Package client plans and runs perl-rename on private links, then publishes each new name without replacing a file.
package client

import (
	"errors"
	"io/fs"
	"strings"
	"syscall"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The codes of the provider.
const (
	CodeFileNotFound     contract.Code = "RENAME_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "RENAME_PERMISSION_DENIED"
	CodeInvalidPattern   contract.Code = "RENAME_INVALID_PATTERN"
	CodeInvalidName      contract.Code = "RENAME_INVALID_NAME"
	CodeNameCollision    contract.Code = "RENAME_NAME_COLLISION"
	CodeTargetExists     contract.Code = "RENAME_TARGET_EXISTS"
	CodeBackupExists     contract.Code = "RENAME_BACKUP_EXISTS"
	CodeOutputConflict   contract.Code = "RENAME_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK made, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (*WrapError) Error() string { return "wrapped program outcome" }

// CodeError is a refusal with a code of the provider. Text names its catalog entries.
type CodeError struct {
	Code               contract.Code
	Text, Path, Detail string
}

func (e *CodeError) Error() string { return string(e.Code) + ": " + e.Path }

// UsageError is an invalid argument. Hint names its catalog entry.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// OverwriteError reports the existing files that a run without consent would replace.
type OverwriteError struct{ Paths []string }

func (e *OverwriteError) Error() string { return "files exist: " + strings.Join(e.Paths, ", ") }

// RuntimeError is a failure that no refusal explains.
type RuntimeError struct{ Detail string }

func (e *RuntimeError) Error() string { return e.Detail }

// patternMessages mark a pattern that Perl refuses, as sources/perl-rename-experiments.txt shows.
// The last one is the message of the expression that this package builds.
var patternMessages = []string{
	" in regex",
	"Eval-group not allowed at runtime",
	"Unknown user-defined property name",
	noGroup,
}

func failure(stderr []byte, rule Rule) error {
	line, _, _ := strings.Cut(strings.TrimSpace(string(stderr)), "\n")
	if rule.Regex {
		for _, message := range patternMessages {
			if strings.Contains(line, message) {
				detail, _, _ := strings.Cut(line, " at (eval ")
				return &CodeError{Code: CodeInvalidPattern, Text: "invalid_pattern", Path: rule.Find, Detail: detail}
			}
		}
	}
	return &RuntimeError{Detail: "perl-rename failed: " + line}
}

// fileError maps an error of the file system on path.
func fileError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return &CodeError{Code: CodeFileNotFound, Text: "file_not_found", Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &CodeError{Code: CodePermissionDenied, Text: "permission_denied", Path: path}
	}
	return &RuntimeError{Detail: err.Error()}
}

func conflict(path string) error {
	return &CodeError{Code: CodeOutputConflict, Text: "output_conflict", Path: path}
}
