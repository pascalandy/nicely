package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// PackageError reports an optional part of gdal that the system does not have.
type PackageError struct{ Package string }

func (e *PackageError) Error() string { return "gdal lacks a part of the package " + e.Package }

// InvalidError reports a value that the client refused before the call. Hint names the entry of the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// report sorts the lines of stderr.
type report struct{ errors, warnings, rest []string }

var line = regexp.MustCompile(`^(ERROR|Warning) \d+: (.*)$`)

// harmless matches what gdal calls an error in a call that worked.
// One cause is a plugin without its library. Another is a band without a valid pixel, or an array of texts, which has no statistics.
// The last one is a schema that gdal first tries as a path.
var harmless = regexp.MustCompile(`cannot open shared object file|no valid pixels found|Statistics can only be computed on|Cannot open file '\{`)

// help matches the lines that gdal adds to an error about its arguments.
var help = regexp.MustCompile(`^(Usage: |Try ')`)

// read keeps the errors, the warnings, and the texts that have no such word.
func read(stderr []byte) report {
	var rep report
	for text := range strings.Lines(string(stderr)) {
		m := line.FindStringSubmatch(strings.TrimSpace(text))
		switch {
		case m == nil:
			if text = strings.TrimSpace(text); text != "" && !help.MatchString(text) {
				rep.rest = append(rep.rest, text)
			}
		case harmless.MatchString(m[2]):
		case m[1] == "ERROR":
			rep.errors = append(rep.errors, m[2])
		default:
			rep.warnings = append(rep.warnings, m[2])
		}
	}
	return rep
}

// noSpace matches a full disk (sources/gdal-errors.txt). gdal writes it without the word ERROR.
var noSpace = regexp.MustCompile(`No space left on device|database or disk is full`)

// GdalError is a call that gdal did not finish. Detail is empty when gdal gave no reason.
type GdalError struct {
	Detail string
	Exit   int
	full   bool
}

func (e *GdalError) Error() string {
	if e.Detail == "" {
		return fmt.Sprintf("gdal ended with the exit %d and gave no reason", e.Exit)
	}
	return e.Detail
}

func (s *session) failed(exit int, stderr []byte) error {
	rep := read(stderr)
	if len(rep.errors) == 0 && exit != 0 {
		rep.errors = rep.rest
	}
	return &GdalError{Detail: s.show(strings.Join(rep.errors, ". ")), Exit: exit, full: noSpace.Match(stderr)}
}

// judge says who must act on an error of gdal. Its texts are too many to sort, so the client reads each input again to the end.
// An input that fails there is the cause. When every input is good, gdal refused the request.
func (s *session) judge(err error, verb string, inputs []string) error {
	var e *GdalError
	if !errors.As(err, &e) || e.full {
		return err
	}
	if strings.HasPrefix(verb, "vsi sozip ") && verb != "vsi sozip create" {
		// The archive is all that these commands take.
		return &DatasetError{e.Error()}
	}
	for _, path := range inputs {
		if bad := s.probe(verb, path); bad != nil {
			var reason *GdalError
			if !errors.As(bad, &reason) {
				return bad
			}
			if reason.Detail == "" {
				return &DatasetError{fmt.Sprintf("%q cannot be read to its end", path)}
			}
			return &DatasetError{reason.Detail}
		}
	}
	if e.Detail == "" {
		return err
	}
	// gdal can also refuse a condition with the exit 0.
	return &RefusedError{e.Detail}
}

func (s *session) probe(verb, path string) error {
	var err error
	switch {
	case strings.HasPrefix(verb, "vsi "), verb == "driver rpftoc create":
		// These commands take any file.
	case strings.HasPrefix(verb, "mdim "):
		// mdim info reads no value, so a copy does.
		private := filepath.Join(s.dir, "probe.zarr")
		_ = os.RemoveAll(private)
		_, err = s.gdal("mdim", "convert", "--input="+local(path), "--output="+private)
	default:
		_, err = s.gdal("dataset", "check", "--input="+local(path))
	}
	return err
}
