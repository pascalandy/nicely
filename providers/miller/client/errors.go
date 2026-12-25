package client

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeFileNotFound      contract.Code = "MILLER_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "MILLER_PERMISSION_DENIED"
	CodeInvalidInput      contract.Code = "MILLER_INVALID_INPUT"
	CodeNotUTF8           contract.Code = "MILLER_NOT_UTF8"
	CodeInvalidExpression contract.Code = "MILLER_INVALID_EXPRESSION"
	CodeUnsafeExpression  contract.Code = "MILLER_UNSAFE_EXPRESSION"
	CodeDataError         contract.Code = "MILLER_DATA_ERROR"
	CodeMixedFields       contract.Code = "MILLER_MIXED_FIELDS"
	CodeEmptyOutput       contract.Code = "MILLER_EMPTY_OUTPUT"
	CodeUnsupportedValue  contract.Code = "MILLER_UNSUPPORTED_VALUE"
	CodeAnswerTooLarge    contract.Code = "MILLER_ANSWER_TOO_LARGE"
	CodeOutputConflict    contract.Code = "MILLER_OUTPUT_CONFLICT"
)

// Error is one refusal or failure with its code. Hint names the fix of a usage error.
type Error struct {
	Code         contract.Code
	Path, Detail string
	Hint         string
}

func (e *Error) Error() string { return string(e.Code) + " " + e.Path + " " + e.Detail }

// WrapError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "outcome of the wrapped program" }

func usage(hint, detail string) error {
	return &Error{Code: contract.UsageInvalid, Hint: hint, Detail: detail}
}

func drift(detail string) error { return &Error{Code: contract.Runtime, Detail: detail} }

// rule maps one stderr pattern of mlr 6.25.0 to a code. The runs in sources hold a message for each part of a pattern.
type rule struct {
	pattern string
	code    contract.Code
	verbs   []string
}

var language = []string{"filter", "put"}

// rules apply in their order. The first match decides.
var rules = []rule{
	{`schema change: first keys`, CodeMixedFields, nil},
	{`(?m)^mlr: data error at `, CodeDataError, nil},
	{`cannot parse DSL expression`, CodeInvalidExpression, language},
	{`function name not found|invoked with \d+ argument|must not override a built-in`, CodeInvalidExpression, language},
	{`expression did not evaluate|must not also contain the "filter" keyword|couldn't assign variable|type-assertion failed`, CodeInvalidExpression, language},
	{`node types must be|is not valid (?:for|on)|has already been defined|subroutine name not found`, CodeInvalidExpression, language},
	{`only valid within|blocks cannot refer to|blocks can only be`, CodeInvalidExpression, language},
	{`header/data length mismatch`, CodeInvalidInput, nil},
	{`JSON parser|unexpected end of JSON|unexpected EOF|invalid character|valid but unmillerable`, CodeInvalidInput, nil},
	{`mlr: yaml:|mlr: recutils:|mlr: Bad line:|mlr: gzip:`, CodeInvalidInput, nil},
	{`unhex: expected integer`, CodeInvalidInput, []string{"unhex"}},
	{`unhandled format string|TZ environment variable|IFS can only be a single character|option ".*" not recognized`, contract.UsageInvalid, nil},
	{`(?m)^Usage: mlr |^mlr:? [a-z0-9-]+: `, contract.UsageInvalid, nil},
}

var compiled = func() []*regexp.Regexp {
	all := make([]*regexp.Regexp, len(rules))
	for i, r := range rules {
		all[i] = regexp.MustCompile(r.pattern)
	}
	return all
}()

// failure maps the end of a failed call. An unknown message gives RUNTIME.
func failure(verb string, files []string, stderr []byte) error {
	text := string(stderr)
	path := ""
	if len(files) > 0 {
		path = files[0]
	}
	for _, file := range files {
		if strings.Contains(text, file) {
			path = file
		}
	}
	for i, r := range rules {
		if (r.verbs == nil || slices.Contains(r.verbs, verb)) && compiled[i].MatchString(text) {
			return &Error{Code: r.code, Path: path, Detail: detail(text), Hint: "option"}
		}
	}
	return drift(detail(text))
}

// detail joins the useful lines of stderr. A usage text ends the message.
func detail(stderr string) string {
	var lines []string
	for line := range strings.SplitSeq(stderr, "\n") {
		if strings.HasPrefix(line, "Usage: ") {
			break
		}
		line = strings.TrimPrefix(strings.TrimSpace(line), "mlr: ")
		if line != "" && line != "exiting due to data error" && line != "cannot parse DSL expression." {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "; ")
}

// typed reports whether err already has a type of this package.
func typed(err error) bool {
	var own *Error
	var wrapped *WrapError
	return errors.As(err, &own) || errors.As(err, &wrapped)
}
