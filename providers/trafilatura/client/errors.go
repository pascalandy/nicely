package client

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const (
	CodeInput contract.Code = "TRAFILATURA_INPUT"
	CodeEmpty contract.Code = "TRAFILATURA_EMPTY"
)

// InputError reports an unreadable, missing, or non-regular HTML input path.
type InputError struct{ Path string }

func (e *InputError) Error() string { return fmt.Sprintf("unreadable input: %s", e.Path) }

// EmptyError reports valid HTML from which Trafilatura extracted no article text.
type EmptyError struct{ Format string }

func (e *EmptyError) Error() string { return fmt.Sprintf("empty article text (%s)", e.Format) }

// UsageError reports an invalid argument or flag combination before running Trafilatura.
type UsageError struct{ Key string }

func (e *UsageError) Error() string { return fmt.Sprintf("invalid usage: %s", e.Key) }

// DetectorMissingError reports that Trafilatura skipped language filtering because py3langid is absent.
type DetectorMissingError struct{ Language string }

func (e *DetectorMissingError) Error() string {
	return fmt.Sprintf("language detector missing for target language %q", e.Language)
}

// RuntimeError reports an unexpected or unmapped Trafilatura failure or malformed document.
type RuntimeError struct{ Detail string }

func (e *RuntimeError) Error() string {
	if e.Detail == "" {
		return "trafilatura runtime error"
	}
	return e.Detail
}

type stderrRule struct {
	pattern      string
	withLanguage bool
	build        func(language string) error
}

// stderrRules maps observed Trafilatura 2.4.0 stderr diagnostics to typed errors.
// Each row cites saved evidence in intake.toml and sources/.
var stderrRules = []stderrRule{
	{
		// Evidence: sources/detector.txt and intake.toml. Trafilatura 2.4.0 without py3langid
		// exits 0 with unfiltered text and emits this warning on stderr.
		pattern:      "Language detector not installed, skipping detection",
		withLanguage: true,
		build:        func(lang string) error { return &DetectorMissingError{Language: lang} },
	},
}

// matchStderr checks observed Trafilatura stderr patterns against stderrRules.
// Unmatched failures fall back to RuntimeError (RUNTIME, exit 1).
func matchStderr(stderr []byte, language string) error {
	if len(stderr) == 0 {
		return nil
	}
	text := string(stderr)
	for _, rule := range stderrRules {
		if rule.withLanguage && language == "" {
			continue
		}
		if strings.Contains(text, rule.pattern) {
			return rule.build(language)
		}
	}
	return nil
}

// outcomeFor converts a typed client error to its contract outcome.
// Any unmatched error defaults to RUNTIME (exit 1).
func outcomeFor(call provider.Call, err error) *contract.Outcome {
	var (
		inputErr    *InputError
		emptyErr    *EmptyError
		usageErr    *UsageError
		detectorErr *DetectorMissingError
	)
	var code contract.Code
	var key string
	switch {
	case errors.As(err, &usageErr):
		code, key = contract.UsageInvalid, usageErr.Key
	case errors.As(err, &inputErr):
		code, key = CodeInput, "bad"
	case errors.As(err, &emptyErr):
		code, key = CodeEmpty, "empty"
	case errors.As(err, &detectorErr):
		code, key = contract.PrereqMissing, "detector"
	default:
		code, key = contract.Runtime, "failed"
	}
	o := provider.Fail(call, code, "trafilatura."+key, "trafilatura."+key+"_hint", nil)
	return &o
}

// outcomePriority ranks failures from the dual-process text/markdown path so
// cancellation, missing prerequisites, and runtime crashes are never masked by
// TRAFILATURA_EMPTY when one child exits early.
func outcomePriority(o *contract.Outcome) int {
	if o == nil {
		return 0
	}
	if o.Signal != 0 {
		return 4
	}
	for _, e := range o.Errors {
		switch e.Code {
		case contract.PrereqMissing:
			return 3
		case contract.Runtime:
			return 2
		}
	}
	return 1
}

// selectFailure picks the highest-priority failure from the primary and
// JSON validation processes. On equal priority, primary wins.
func selectFailure(primary, validation *contract.Outcome) *contract.Outcome {
	if outcomePriority(validation) > outcomePriority(primary) {
		return validation
	}
	return primary
}
