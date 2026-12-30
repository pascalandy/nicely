package client

import (
	"bytes"
	"fmt"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "DATEUTILS_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "DATEUTILS_PERMISSION_DENIED"
	CodeInvalidText      contract.Code = "DATEUTILS_INVALID_TEXT"
	CodeInvalidDate      contract.Code = "DATEUTILS_INVALID_DATE"
	CodeInvalidDuration  contract.Code = "DATEUTILS_INVALID_DURATION"
	CodePartMissing      contract.Code = "DATEUTILS_PART_MISSING"
	CodeOutOfRange       contract.Code = "DATEUTILS_OUT_OF_RANGE"
	CodeUnknownZone      contract.Code = "DATEUTILS_UNKNOWN_ZONE"
	CodeUnknownLocale    contract.Code = "DATEUTILS_UNKNOWN_LOCALE"
	// The last two codes are warnings, not errors.
	CodeDateAdjusted contract.Code = "DATEUTILS_DATE_ADJUSTED"
	CodePartIgnored  contract.Code = "DATEUTILS_PART_IGNORED"
)

// OutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports a refusal under the code that names its fix.
// Line is the line of the input file, or 0 for an argument.
type SubjectError struct {
	Code    contract.Code
	Subject string
	Line    int
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// UsageError reports an invalid flag or argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of dateadd that no rule maps.
type RuntimeError struct{ Reason string }

func (e *RuntimeError) Error() string { return "dateadd failed: " + e.Reason }

func refuse(code contract.Code, subject string, line int) error {
	return &SubjectError{Code: code, Subject: subject, Line: line}
}

// stderrRules maps the messages of exit 1 that sources/dateadd-experiments.txt records.
// The client checks dates and durations before the run, so only a zone can fail there.
var stderrRules = []struct {
	pattern string
	build   func(o Options) error
}{
	{"cannot find zone specified in --zone", func(o Options) error { return refuse(CodeUnknownZone, o.Zone, 0) }},
	{"cannot find zone specified in --from-zone", func(o Options) error { return refuse(CodeUnknownZone, o.FromZone, 0) }},
}

func mapFailure(exit int, stderr []byte, o Options) error {
	for _, rule := range stderrRules {
		if exit == 1 && bytes.Contains(stderr, []byte(rule.pattern)) {
			return rule.build(o)
		}
	}
	return &RuntimeError{Reason: fmt.Sprintf("exit %d", exit)}
}
