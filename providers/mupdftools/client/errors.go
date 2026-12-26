package client

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Own codes of the provider. The manifest declares each one with its exit.
const (
	CodeFileNotFound       contract.Code = "MUPDFTOOLS_FILE_NOT_FOUND"
	CodePermissionDenied   contract.Code = "MUPDFTOOLS_PERMISSION_DENIED"
	CodeInputInvalid       contract.Code = "MUPDFTOOLS_INPUT_INVALID"
	CodeDamaged            contract.Code = "MUPDFTOOLS_DAMAGED"
	CodeNotPDF             contract.Code = "MUPDFTOOLS_NOT_PDF"
	CodePasswordRequired   contract.Code = "MUPDFTOOLS_PASSWORD_REQUIRED"
	CodePasswordWrong      contract.Code = "MUPDFTOOLS_PASSWORD_WRONG"
	CodeNotEncrypted       contract.Code = "MUPDFTOOLS_NOT_ENCRYPTED"
	CodePageOutOfRange     contract.Code = "MUPDFTOOLS_PAGE_OUT_OF_RANGE"
	CodeObjectNotFound     contract.Code = "MUPDFTOOLS_OBJECT_NOT_FOUND"
	CodePatternInvalid     contract.Code = "MUPDFTOOLS_PATTERN_INVALID"
	CodeBoxMissing         contract.Code = "MUPDFTOOLS_BOX_MISSING"
	CodeSignatureMissing   contract.Code = "MUPDFTOOLS_SIGNATURE_MISSING"
	CodeCertificateInvalid contract.Code = "MUPDFTOOLS_CERTIFICATE_INVALID"
	CodeEmptyOutput        contract.Code = "MUPDFTOOLS_EMPTY_OUTPUT"
	CodeLanguageMissing    contract.Code = "MUPDFTOOLS_LANGUAGE_MISSING"
	CodeScriptFailed       contract.Code = "MUPDFTOOLS_SCRIPT_FAILED"
	CodeOutputInvalid      contract.Code = "MUPDFTOOLS_OUTPUT_INVALID"
	CodeOutputConflict     contract.Code = "MUPDFTOOLS_OUTPUT_CONFLICT"
)

// Error is a refusal or a failure with its own code. Subject is the path or the value that it names.
type Error struct {
	Code    contract.Code
	Subject string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// OutcomeError carries an outcome that the SDK built, such as PREREQ_MISSING or a signal.
type OutcomeError struct{ Outcome contract.Outcome }

func (e *OutcomeError) Error() string { return "outcome of the wrapped program" }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// UsageError reports an invalid argument. Hint is the last part of a hint in the catalog.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return e.Err.Error() }
func (e *RuntimeError) Unwrap() error { return e.Err }

// diagnostics maps the stderr of mutool 1.28.7 to codes, in order. Sources: sources/mutool-experiments.txt and,
// for E-BROKEN-DATA, E-MESSAGES and E-BLANK, sources/mutool-damage.txt. Many of these lines come after exit 0.
var diagnostics = []struct {
	pattern string
	code    contract.Code
}{
	{"cannot authenticate password", CodePasswordRequired},            // E-LOCKED
	{"regcomp failure", CodePatternInvalid},                           // E-PATTERN
	{"Tesseract language initialisation failed", CodeLanguageMissing}, // E-LANGUAGE
	{"Failed to obtain public key", CodeCertificateInvalid},           // E-CERTIFICATE
	{"Invalid pfx file", CodeCertificateInvalid},                      // E-CERTIFICATE
	{"No box found for page", CodeBoxMissing},                         // E-BOX, after exit 0
	{"No signatures found!", CodeSignatureMissing},                    // E-UNSIGNED, after exit 0
	{"cannot find page", CodeObjectNotFound},                          // E-OBJECT
	{"no objects found", CodeInputInvalid},                            // E-DAMAGED
	{repairNote, CodeDamaged},                                         // E-BROKEN-DATA, after exit 0
	{"premature end", CodeInputInvalid},                               // E-BROKEN-DATA
	{"possibly truncated", CodeInputInvalid},                          // E-MESSAGES
	{"treating as end of file", CodeInputInvalid},                     // E-MESSAGES
	{"ignoring zlib error", CodeInputInvalid},                         // E-BROKEN-DATA
	{"ignoring compression error", CodeInputInvalid},                  // E-MESSAGES
	{"padding truncated image", CodeInputInvalid},                     // E-BROKEN-DATA
	{"cannot decode image", CodeInputInvalid},                         // E-MESSAGES
	{"cannot render image on page", CodeInputInvalid},                 // E-BLANK
	{"cannot decode jbig2", CodeInputInvalid},                         // E-MESSAGES
	{"corrupt object stream", CodeInputInvalid},                       // E-MESSAGES
	{"error during interpretation", CodeInputInvalid},                 // E-BROKEN-DATA
	{"ignoring rest of page", CodeInputInvalid},                       // E-MESSAGES
	{"cannot draw '", CodeInputInvalid},                               // E-DAMAGED
	{"No such file or directory", CodeInputInvalid},                   // E-CREATE, a file that a page names
}

// onlyWarnings accepts an empty stderr, or one where each line is a warning (E-BLANK, the whole raw JPEG 2000 file).
var onlyWarnings = regexp.MustCompile(`^(warning: [^\n]*\n?)*$`)

// repairNote is the line of mutool when it rebuilds the object list of a cut or damaged PDF.
const repairNote = "warning: repairing PDF document"

// inputErrors holds the classes of MuPDF errors that blame the data of a file. After a failed run, such a line
// names a damaged or unknown input. System and argument errors stay unmapped. mutool can print it in the middle of
// a line. Source: sources/mutool-damage.txt (E-CLASSES).
var inputErrors = regexp.MustCompile(`(format|syntax|library|limit|unsupported) error: `)

// diagnose returns the typed error of the first pattern in the text of a run, or nil.
// Only a session that repairs accepts a damaged PDF.
func (s session) diagnose(input, text string) error {
	for _, d := range diagnostics {
		if s.repairs && d.code == CodeDamaged {
			continue
		}
		if strings.Contains(text, d.pattern) {
			return &Error{Code: d.code, Subject: input}
		}
	}
	return nil
}
