package client

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The own codes of the provider, as manifest.toml declares them.
const (
	CodeOutputConflict contract.Code = "GDAL_OUTPUT_CONFLICT"
	CodeDatasetInvalid contract.Code = "GDAL_DATASET_INVALID"
	CodeValueRefused   contract.Code = "GDAL_VALUE_REFUSED"
	CodeFolderExists   contract.Code = "GDAL_FOLDER_EXISTS"
)

// WrapError carries the outcome that sdk/wrap already decided, such as a missing program or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the wrapped program did not finish" }

// OverwriteRequiredError reports an output that exists.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "the output exists: " + e.Path }

// FolderExistsError reports an output folder that exists. The client never replaces a folder.
type FolderExistsError struct{ Path string }

func (e *FolderExistsError) Error() string { return "the output folder exists: " + e.Path }

// ConflictError reports an output that another program changed during the work.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "the output changed during the work: " + e.Path }

// DatasetError reports an input that gdal cannot open or read in full.
type DatasetError struct{ Detail string }

func (e *DatasetError) Error() string { return e.Detail }

// RefusedError reports a value or a combination that gdal refused for this input.
type RefusedError struct{ Detail string }

func (e *RefusedError) Error() string { return e.Detail }

// InvalidError reports a value that the client refused before the call. Hint names the entry of the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// report sorts the lines of stderr.
type report struct{ errors, warnings []string }

var line = regexp.MustCompile(`^(ERROR|Warning) \d+: (.*)$`)

// harmless matches what gdal calls an error in a call that worked.
// The causes are a plugin without its library, a band without a valid pixel, and a schema that gdal first tries as a path.
var harmless = regexp.MustCompile(`cannot open shared object file|no valid pixels found|Cannot open file '\{`)

// read keeps the errors and the warnings.
func read(stderr []byte) report {
	var rep report
	for text := range strings.Lines(string(stderr)) {
		m := line.FindStringSubmatch(strings.TrimSpace(text))
		switch {
		case m == nil, harmless.MatchString(m[2]):
		case m[1] == "ERROR":
			rep.errors = append(rep.errors, m[2])
		default:
			rep.warnings = append(rep.warnings, m[2])
		}
	}
	return rep
}

// patterns sort the errors of gdal. Each line was seen in sources/gdal-runs.txt. The first match decides.
var patterns = []struct {
	text  *regexp.Regexp
	input bool
}{
	{regexp.MustCompile(`must be specified|require(s|\(s\)) that|should be defined|already exists`), false},
	{regexp.MustCompile(`not recognized as being in a supported file format|No such file or directory|not a valid \.zip file|No identifiable driver`), true},
	{regexp.MustCompile(`CURL error|TIFFReadDirectory|TIFFFetch|TIFFReadEncoded|TIFFFillStrip|IReadBlock failed|JSON parsing error|Failed to read|Read error|[Cc]orrupt|[Tt]runcated`), true},
	{regexp.MustCompile(`[Ii]nvalid value|Expected .* value for argument|crs not found|[Uu]nknown (field|step)|does not exist|[Cc]annot find|not found|must be|should be|[Mm]utually exclusive|[Rr]equired|[Ss]pecify`), false},
	{regexp.MustCompile(`not supported|[Uu]nsupported|does not support|[Oo]nly .* supported|has no CRS|out of (range|bounds)|outside|too (large|small|big)|Unexpected token|syntax error|no such (column|table)|SQL Expression|not allowed|lacks|[Cc]annot (compute|create|reproject|guess|invert)`), false},
}

func (s *session) refusal(rep report, exit int) error {
	if len(rep.errors) == 0 {
		return fmt.Errorf("gdal ended with the exit %d and gave no reason", exit)
	}
	detail := s.show(strings.Join(rep.errors, ". "))
	for _, p := range patterns {
		if p.text.MatchString(detail) {
			if p.input {
				return &DatasetError{detail}
			}
			return &RefusedError{detail}
		}
	}
	return errors.New(detail)
}
