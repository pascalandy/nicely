package client

import (
	"errors"
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const (
	CodeInputInvalid   contract.Code = "PDFGREP_INPUT_INVALID"
	CodePatternInvalid contract.Code = "PDFGREP_PATTERN_INVALID"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// InvalidError reports a refused option or path. Hint and Detail each end a catalog ID. Values fills the detail.
type InvalidError struct {
	Hint, Detail string
	Values       map[string]any
}

func (e *InvalidError) Error() string { return "refused: " + e.Detail }

// DocumentError reports a named file that pdfgrep cannot open as a PDF document.
type DocumentError struct{ Path string }

func (e *DocumentError) Error() string { return "PDF file does not open: " + e.Path }

// PatternError reports a pattern that pdfgrep cannot compile.
type PatternError struct{ Detail string }

func (e *PatternError) Error() string { return "invalid pattern: " + e.Detail }

var errShape = errors.New("pdfgrep wrote an unexpected output")

// invalid takes the values as pairs of a name and a value.
func invalid(hint, detail string, pairs ...any) error {
	values := map[string]any{}
	for i := 0; i+1 < len(pairs); i += 2 {
		values[pairs[i].(string)] = pairs[i+1]
	}
	return &InvalidError{hint, detail, values}
}

const (
	linePrefix  = "pdfgrep: "
	notOpened   = "Could not open "
	pageLost    = "Could not search in page "
	withoutText = "File does not contain text: "
	pcrePrefix  = "Error compiling PCRE pattern: "
)

// patternRows holds the messages of the part "refused patterns" of sources/pdfgrep-runs.txt.
var patternRows = []string{
	pcrePrefix,
	"Unmatched ",
	"Invalid regular expression",
	"Invalid preceding regular expression",
	"Invalid content of ",
	"Invalid range end",
	"Invalid character class name",
	"Invalid collation character",
	"Invalid back reference",
	"Trailing backslash",
	"Regular expression too big",
}

func stderrLines(stderr string) []string {
	text := strings.TrimSuffix(stderr, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// mapFailure maps an exit other than 0 and 1.
func mapFailure(exit int, stderr string, original func(string) string) error {
	if exit == 2 {
		for _, line := range stderrLines(stderr) {
			line = strings.TrimPrefix(line, linePrefix)
			if path, found := strings.CutPrefix(line, notOpened); found {
				if named := original(path); named != "" {
					return &DocumentError{named}
				}
				continue
			}
			for _, start := range patternRows {
				if strings.HasPrefix(line, start) {
					return &PatternError{strings.TrimPrefix(line, pcrePrefix)}
				}
			}
		}
	}
	return fmt.Errorf("unexpected exit %d of pdfgrep", exit)
}
