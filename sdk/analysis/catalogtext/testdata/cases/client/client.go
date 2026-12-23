// Package client models a provider client package whose error fields flow
// into a provider package across package boundaries.
package client

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// UsageError mixes a prose-tainted Detail field, a raw-error field, an
// internal-only Reason field, and a clean Outside stderr field.
type UsageError struct { // want UsageError:"fields\\(Detail=prose,Raw=rawerr,Reason=prose\\)"
	Detail  string
	Raw     string
	Reason  string
	Outside string
}

func (e *UsageError) Error() string { return e.Detail } // want Error:"func\\(ret=prose\\)"

// TrainingError models a table-driven prose field like zstd's InvalidTrainingError.
type TrainingError struct { // want TrainingError:"fields\\(Detail=prose\\)"
	Detail string
}

func (e *TrainingError) Error() string { return e.Detail } // want Error:"func\\(ret=prose\\)"

// SpecError models concatenated prose plus err.Error() like editly's InvalidSpecError.
type SpecError struct { // want SpecError:"fields\\(Detail=prose\\+rawerr\\)"
	Detail string
}

func (e *SpecError) Error() string { return e.Detail } // want Error:"func\\(ret=prose,ret=rawerr\\)"

var trainingRules = []struct {
	pattern string
	detail  string
}{
	{"not enough samples", "not enough training samples"},
}

var stderrPattern = regexp.MustCompile(`(?i)unknown option`)

// CheckLevel sets prose on Detail and Reason, raw err.Error() on Raw,
// and wrapped-tool stderr on Outside.
func CheckLevel(level int, path string, stderr string) error { // want CheckLevel:"func\\(ret=ownerr\\)"
	if level < 0 {
		return &UsageError{
			Detail: "level out of range",
			Reason: "level out of range",
		}
	}
	if _, err := os.Stat(path); err != nil {
		return &UsageError{Raw: err.Error()}
	}
	if strings.Contains(stderr, "not enough samples") {
		for _, rule := range trainingRules {
			if strings.HasPrefix(stderr, rule.pattern) {
				return &TrainingError{Detail: rule.detail}
			}
		}
	}
	if stderrPattern.MatchString(stderr) || stderr == "invalid argument" {
		return &UsageError{
			Reason:  "wrapped tool rejected argument",
			Outside: strings.TrimSpace(stderr),
		}
	}
	return nil
}

// ParseSpec stores both hardcoded prose and err.Error() in SpecError.Detail.
func ParseSpec(path string) error { // want ParseSpec:"func\\(ret=ownerr\\)"
	if _, err := os.ReadFile(path); err != nil {
		return &SpecError{Detail: "invalid JSON5 spec: " + err.Error()}
	}
	return nil
}

// OwnValidationError returns an error constructed from Nicely's own prose.
func OwnValidationError() error { // want OwnValidationError:"func\\(ret=ownerr\\)"
	return errors.New("volume must be a number or percent")
}

// OwnFormattedError returns a formatted error with Nicely's own prose.
func OwnFormattedError(name string) error { // want OwnFormattedError:"func\\(ret=ownerr\\)"
	return fmt.Errorf("unknown transition name %q", name)
}

// OutsideStatError returns an OS error directly without wrapping own prose.
func OutsideStatError(path string) error {
	_, err := os.Stat(path)
	return err
}
