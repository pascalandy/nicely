// Package client wraps the local jobs of rsync behind typed requests, errors, and safe publication.
package client

import (
	"errors"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeFileNotFound        contract.Code = "RSYNC_FILE_NOT_FOUND"
	CodePermissionDenied    contract.Code = "RSYNC_PERMISSION_DENIED"
	CodeEmptyInput          contract.Code = "RSYNC_EMPTY_INPUT"
	CodeInvalidBatch        contract.Code = "RSYNC_INVALID_BATCH"
	CodeBatchMismatch       contract.Code = "RSYNC_BATCH_MISMATCH"
	CodeDestinationConflict contract.Code = "RSYNC_DESTINATION_CONFLICT"
	CodeOutputConflict      contract.Code = "RSYNC_OUTPUT_CONFLICT"
	CodeOutputExists        contract.Code = "RSYNC_OUTPUT_EXISTS"
	CodeSyncIncomplete      contract.Code = "RSYNC_SYNC_INCOMPLETE"
)

// Error is a refusal or a failure with the code that the command answers.
// Hint names the catalog entry of an invalid argument. Path names the affected file.
type Error struct {
	Code   contract.Code
	Path   string
	Hint   string
	Detail string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Path + " " + e.Detail }

// OutcomeError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "wrapped program outcome" }

func coded(code contract.Code, path string) error { return &Error{Code: code, Path: path} }

func usage(hint, detail string) error {
	return &Error{Code: contract.UsageInvalid, Hint: hint, Detail: detail}
}

func drift(detail string) error { return &Error{Code: contract.Runtime, Detail: detail} }

// stderrRules maps the diagnostics of rsync 3.5.2 that the intake experiments record.
var stderrRules = []struct {
	pattern string
	code    contract.Code
}{
	{"could not make way for new ", CodeDestinationConflict},
	{" failed: no such file or directory (2)", CodeFileNotFound},
	{": permission denied (13)", CodePermissionDenied},
}

var quotedPath = regexp.MustCompile(`(?m)^rsync: .*"([^"\n]+)"(?: \(in [^)\n]*\))? failed: `)

func mapFailure(path string, ended wrap.Ended) error {
	lower := strings.ToLower(string(ended.Stderr))
	for _, rule := range stderrRules {
		if strings.Contains(lower, rule.pattern) {
			// The diagnostic names the entry inside a folder that the caller must repair.
			if m := quotedPath.FindSubmatch(ended.Stderr); m != nil {
				path = string(m[1])
			}
			return coded(rule.code, path)
		}
	}
	return drift("unmapped rsync failure")
}

// incomplete reports a transfer that did not end as planned, with the first diagnostic of rsync.
func incomplete(path string, ended wrap.Ended) error {
	detail := "exit " + strconv.Itoa(ended.Exit)
	for line := range strings.SplitSeq(string(ended.Stderr), "\n") {
		if strings.HasPrefix(line, "rsync: ") {
			detail = line
			break
		}
	}
	return &Error{Code: CodeSyncIncomplete, Path: path, Detail: detail}
}

// batchExits are the exits of rsync 3.5.2 for a file that is no complete batch of one file.
// They mean a folder batch, another protocol, a path outside the folder, a broken stream, and a stream that stops early.
var batchExits = map[int]bool{1: true, 2: true, 4: true, 12: true, 30: true}

func mapPath(path, hint string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return coded(CodeFileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return coded(CodePermissionDenied, path)
	default:
		return usage(hint, err.Error())
	}
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return coded(contract.ConfirmationRequired, path)
	case errors.Is(err, fs.ErrNotExist):
		return coded(CodeFileNotFound, path)
	case errors.Is(err, platform.ErrOutputChanged):
		return coded(CodeOutputConflict, path)
	case errors.Is(err, fs.ErrPermission):
		return coded(CodePermissionDenied, path)
	default:
		return usage("output", err.Error())
	}
}

func mapPublish(path string, err error) error {
	var known *Error
	var outcome *OutcomeError
	if errors.As(err, &known) || errors.As(err, &outcome) {
		return err
	}
	mapped := mapOutput(path, err)
	if errors.As(mapped, &known) && known.Code == contract.UsageInvalid {
		return drift(err.Error())
	}
	return mapped
}
