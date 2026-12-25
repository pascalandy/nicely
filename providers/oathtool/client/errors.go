package client

import (
	"bytes"
	"fmt"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "OATHTOOL_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "OATHTOOL_PERMISSION_DENIED"
	CodeInvalidKey       contract.Code = "OATHTOOL_INVALID_KEY"
	CodeNoMatch          contract.Code = "OATHTOOL_NO_MATCH"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// KeyFileError reports a refusal about the key file under the code that names its fix.
type KeyFileError struct {
	Code contract.Code
	Path string
}

func (e *KeyFileError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// NoMatchError reports a code that matches no position of the window.
type NoMatchError struct{ Window int64 }

func (e *NoMatchError) Error() string { return fmt.Sprintf("no match in a window of %d", e.Window) }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of oathtool that no rule maps.
type RuntimeError struct{ Reason string }

func (e *RuntimeError) Error() string { return "oathtool failed: " + e.Reason }

// stderrRules maps the messages that sources/oathtool-experiments.txt records.
var stderrRules = []struct {
	exit    int
	pattern string
	build   func(path string, window int64) error
}{
	{1, "hex decoding of secret key failed", invalidKey},
	{1, "base32 decoding failed", invalidKey},
	{2, "not found in range", func(_ string, window int64) error { return &NoMatchError{Window: window} }},
}

func invalidKey(path string, _ int64) error {
	return &KeyFileError{Code: CodeInvalidKey, Path: path}
}

func mapFailure(exit int, stderr []byte, path string, window int64) error {
	for _, rule := range stderrRules {
		if exit == rule.exit && bytes.Contains(stderr, []byte(rule.pattern)) {
			return rule.build(path, window)
		}
	}
	return &RuntimeError{Reason: fmt.Sprintf("exit %d", exit)}
}
