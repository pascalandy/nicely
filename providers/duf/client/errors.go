// Package client wraps duf behind typed filesystems and errors.
package client

import (
	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider, as manifest.toml declares them.
const (
	CodePathNotFound     contract.Code = "DUF_PATH_NOT_FOUND"
	CodePermissionDenied contract.Code = "DUF_PERMISSION_DENIED"
)

// WrapOutcomeError carries a prebuilt SDK outcome, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// Error is a typed refusal or failure. Reason names its catalog entries,
// duf.error.<Reason> and duf.hint.<Reason>. Value is the input that it refuses.
type Error struct {
	Code   contract.Code
	Reason string
	Value  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Reason }

func runtimeError() error { return &Error{Code: contract.Runtime, Reason: "runtime"} }
