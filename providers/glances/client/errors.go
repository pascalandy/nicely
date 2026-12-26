// Package client wraps glances behind typed statistics, exports, and errors.
package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "GLANCES_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "GLANCES_PERMISSION_DENIED"
	CodeInvalidTemplate  contract.Code = "GLANCES_INVALID_TEMPLATE"
	CodeStatNotFound     contract.Code = "GLANCES_STAT_NOT_FOUND"
	CodeNoData           contract.Code = "GLANCES_NO_DATA"
	CodeColumnsChanged   contract.Code = "GLANCES_COLUMNS_CHANGED"
	CodeOutputConflict   contract.Code = "GLANCES_OUTPUT_CONFLICT"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// glances.error.<Reason> and glances.hint.<Reason>. Value is the input that it refuses.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

func runtimeError() error { return &Error{Code: contract.Runtime, Reason: "runtime"} }

// Usage refuses an input of the caller.
func Usage(reason, value string) error {
	return &Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

// templateFailed starts the message of glances 5.0.0 for a template that it
// cannot render, as sources/glances-runs.txt shows it.
const templateFailed = "--fetch: the template failed: "

// templateFrame names the frame of the template in a Python traceback. glances
// 5.0.0 ends with one for a failure such as a division by zero, as
// sources/glances-template-export-runs.txt shows it.
const templateFrame = "  File \"<template>\", line "

// mapStderr maps a failed run. An unknown failure is RUNTIME.
func mapStderr(stderr []byte) error {
	if rest, found := strings.CutPrefix(string(stderr), templateFailed); found {
		cause, _, _ := strings.Cut(rest, "\n")
		return &Error{Code: CodeInvalidTemplate, Reason: "invalid_template", Value: cause}
	}
	if _, rest, found := strings.Cut(string(stderr), templateFrame); found {
		lines := strings.Split(strings.TrimSpace(rest), "\n")
		return &Error{Code: CodeInvalidTemplate, Reason: "invalid_template", Value: lines[len(lines)-1]}
	}
	return runtimeError()
}

// inputError maps a template path that cannot be read.
func inputError(err error, path string) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return Usage("not_a_file", path)
}

// checkError maps a refusal of the output path before the run. Every one is a fault of the path.
func checkError(err error, path string) error {
	var typed *Error
	if mapped := outputError(err, path); errors.As(mapped, &typed) && typed.Code != contract.Runtime {
		return mapped
	}
	return Usage("bad_output", path)
}

// outputError maps a failure of the output path, before or during publication.
func outputError(err error, path string) error {
	var typed *Error
	var wrapped *WrapOutcomeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &typed), errors.As(err, &wrapped):
		return err
	case errors.Is(err, fs.ErrExist):
		return &Error{Code: contract.ConfirmationRequired, Value: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &Error{Code: CodeOutputConflict, Reason: "output_conflict", Value: path}
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "output_parent", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "output_permission", Value: path}
	case errors.Is(err, fs.ErrInvalid):
		return Usage("bad_output", path)
	}
	return runtimeError()
}
