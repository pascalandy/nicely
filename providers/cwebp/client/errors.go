package client

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/runner"
)

// Own error codes, which the manifest declares.
const (
	CodeOutputConflict contract.Code = "CWEBP_OUTPUT_CONFLICT"
	CodeInvalidMedia   contract.Code = "CWEBP_INVALID_MEDIA"
)

// WrapError carries an outcome that sdk/wrap already made, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "cwebp prerequisite or process outcome" }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed while the encoder ran.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InvalidMediaError reports an input that is damaged, or whose format the command does not take.
type InvalidMediaError struct{ Path string }

func (e *InvalidMediaError) Error() string { return "unreadable image: " + e.Path }

// InvalidError reports a path or a parameter that the caller must change.
type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

// stderrRules maps the diagnostics of cwebp 1.6.0 to typed errors. Each row names its saved source.
var stderrRules = []struct {
	pattern string
	build   func(path string) error
}{
	// sources/probes.txt
	{"Cannot read input picture file", func(p string) error { return &InvalidMediaError{Path: p} }},
	{"Cannot crop picture", func(p string) error { return &InvalidError{errors.New("invalid crop")} }},
}

func mapStderr(path string, stderr []byte) error {
	for _, rule := range stderrRules {
		if strings.Contains(string(stderr), rule.pattern) {
			return rule.build(path)
		}
	}
	return errors.New("cwebp failed without a known diagnostic")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{Path: path}
	default:
		return err
	}
}

// Interruption identifies a stopped tool or a signal during local verification.
func Interruption(ctx context.Context, err error) contract.Signal {
	var wrapped *WrapError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome.Signal
	}
	var cause runner.SignalCause
	if errors.Is(err, context.Canceled) && errors.As(context.Cause(ctx), &cause) {
		return contract.StopSignal(cause.Signal)
	}
	return contract.NoSignal
}
