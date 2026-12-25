package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound       contract.Code = "HUNSPELL_FILE_NOT_FOUND"
	CodePermissionDenied   contract.Code = "HUNSPELL_PERMISSION_DENIED"
	CodeInvalidText        contract.Code = "HUNSPELL_INVALID_TEXT"
	CodeInvalidDocument    contract.Code = "HUNSPELL_INVALID_DOCUMENT"
	CodeUnsupportedFormat  contract.Code = "HUNSPELL_UNSUPPORTED_FORMAT"
	CodeEmptyInput         contract.Code = "HUNSPELL_EMPTY_INPUT"
	CodeNotOneWord         contract.Code = "HUNSPELL_NOT_ONE_WORD"
	CodeDictionaryNotFound contract.Code = "HUNSPELL_DICTIONARY_NOT_FOUND"
	CodeInvalidDictionary  contract.Code = "HUNSPELL_INVALID_DICTIONARY"
	CodeOutputConflict     contract.Code = "HUNSPELL_OUTPUT_CONFLICT"

	// CodeUnsupportedCharacters is a warning, not an error.
	CodeUnsupportedCharacters contract.Code = "HUNSPELL_UNSUPPORTED_CHARACTERS"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports a refusal about one path or dictionary, under the code that names its fix.
type SubjectError struct {
	Code    contract.Code
	Subject string
	Line    int
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// OldVersionError reports a Hunspell release older than the tested one.
type OldVersionError struct{ Found string }

func (e *OldVersionError) Error() string { return "hunspell is too old: " + e.Found }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of hunspell that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "hunspell failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// stderrRules maps the messages that sources/hunspell-experiments.txt records.
// hunspell exits 0 with each of them except the first, so every run is checked.
var stderrRules = []struct {
	pattern string
	code    contract.Code
}{
	{"Can't open affix or dictionary files", CodeDictionaryNotFound},
	{"Hash Manager Error", CodeInvalidDictionary},
	{"missing or bad word count in the dic file", CodeInvalidDictionary},
	{"empty dic file", CodeInvalidDictionary},
	{"error - iconv_open: ", CodeInvalidDictionary},
}

// lostCharacters is what hunspell prints when the dictionary encoding lacks a character of the text.
// It then accepts the word without a check.
const lostCharacters = "error - iconv: "

func mapStderr(dictionary string, exit int, stderr []byte) error {
	text := string(stderr)
	for _, rule := range stderrRules {
		if strings.Contains(text, rule.pattern) {
			return &SubjectError{Code: rule.code, Subject: dictionary}
		}
	}
	if exit != 0 {
		return &RuntimeError{Err: fmt.Errorf("exit %d", exit)}
	}
	return nil
}
