package client

import (
	"encoding/csv"
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// WrapError carries an outcome that sdk/wrap already mapped.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "jpegoptim prerequisite or process failure" }

// InvalidError reports what the caller must correct: the "input", the "output" or the "settings".
type InvalidError struct {
	Part, Path string
	Cause      error
}

func (e *InvalidError) Error() string { return e.Cause.Error() }

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was authorized.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InputError reports an input that is not an undamaged JPEG.
type InputError struct{ Path string }

func (e *InputError) Error() string { return "input is not a valid JPEG: " + e.Path }

// TooLargeError reports an input over MaxPixels or MaxBytes.
type TooLargeError struct{ Path string }

func (e *TooLargeError) Error() string { return "input is too large: " + e.Path }

var errReport = errors.New("unreadable jpegoptim report")

// report is one line of jpegoptim --csv.
type report struct {
	before, after int64
	optimized     bool
}

// refused is the prefix of the last CSV field when jpegoptim rejects an input.
// The saved sources/jpegoptim-reports.txt shows each rejection with exit 1.
const refused = "error: "

// readReport decodes the CSV report. It returns true when jpegoptim rejected the input.
func readReport(text []byte) (report, bool, error) {
	reader := csv.NewReader(strings.NewReader(string(text)))
	reader.FieldsPerRecord = -1
	rows, err := reader.ReadAll()
	if err != nil || len(rows) != 1 {
		return report{}, false, errReport
	}
	row := rows[0]
	last := row[len(row)-1]
	if strings.HasPrefix(last, refused) {
		return report{}, true, nil
	}
	if len(row) != 8 || (last != "optimized" && last != "skipped") {
		return report{}, false, errReport
	}
	before, errBefore := strconv.ParseInt(row[4], 10, 64)
	after, errAfter := strconv.ParseInt(row[5], 10, 64)
	if errBefore != nil || errAfter != nil || before < 1 || after < 1 {
		return report{}, false, errReport
	}
	return report{before: before, after: after, optimized: last == "optimized"}, false, nil
}

// destination maps a failure of platform.FileOutput, or returns fallback.
func destination(err error, path string, fallback error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	}
	return fallback
}
