package client

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

const (
	CodeInputInvalid    contract.Code = "LIBRSVG_INPUT_INVALID"
	CodeObjectMissing   contract.Code = "LIBRSVG_OBJECT_MISSING"
	CodeResourceMissing contract.Code = "LIBRSVG_RESOURCE_MISSING"
	CodeOutputConflict  contract.Code = "LIBRSVG_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// DrawingError reports an SVG file that rsvg-convert cannot draw. Cause ends a catalog ID.
type DrawingError struct{ Path, Cause string }

func (e *DrawingError) Error() string { return "bad SVG file: " + e.Path }

// ObjectError reports an SVG file without the requested object.
type ObjectError struct{ Path string }

func (e *ObjectError) Error() string { return "no such object: " + e.Path }

// MissingError reports linked files that rsvg-convert dropped.
type MissingError struct{ Count int }

func (e *MissingError) Error() string { return "linked files are missing" }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that changed after its replacement was allowed.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// fileErrors holds the stderr texts of sources/rsvg-convert-experiments.txt that blame one input.
// The path stands between before and after. The first row that fits wins.
var fileErrors = []struct{ before, after, within, cause string }{
	{"Error reading SVG ", ": ", "XML_PARSE_HUGE", "huge"},
	{"Error reading SVG ", ": ", "", "read"},
	{"Error rendering SVG ", ": exceeded more than", "", "limit"},
	{"The SVG ", " has no dimensions", "", "size"},
	{"File ", " does not have an object with id ", "", "object"},
}

// optionErrors holds the texts of the same source that blame an option.
var optionErrors = []struct{ start, within, hint string }{
	{"error: Invalid value: ", "can not be parsed as a CSS color value", "color"},
	{"error: invalid language tag: ", "", "language"},
	{"Error reading stylesheet: ", "", "stylesheet"},
	{"The resulting image would be larger than 32767 pixels", "", "side"},
	{"Error rendering SVG ", ": rendering error: InvalidSize", "scale"},
	{"Error rendering SVG ", ": rendering error: InvalidMatrix", "scale"},
	{"Error rendering SVG ", ": No Memory", "scale"},
	{"Error rendering SVG ", ": The resulting image would be larger than 32767 pixels", "scale"},
}

// textLost reports the warning before a file that shows a placeholder instead of the text, or before another error.
func textLost(stderr []byte) bool {
	return bytes.Contains(stderr, []byte("failed to create cairo scaled font"))
}

func mapStderr(inputs []string, stderr []byte) error {
	if textLost(stderr) {
		return invalid("scale", "the text cannot be drawn at this size")
	}
	text := string(stderr)
	for _, row := range fileErrors {
		for _, path := range inputs {
			if !strings.HasPrefix(text, row.before+local(path)+row.after) || !strings.Contains(text, row.within) {
				continue
			}
			if row.cause == "object" {
				return &ObjectError{path}
			}
			return &DrawingError{path, row.cause}
		}
	}
	for _, row := range optionErrors {
		if strings.HasPrefix(text, row.start) && strings.Contains(text, row.within) {
			return invalid(row.hint, "rsvg-convert refused the value")
		}
	}
	return errors.New("rsvg-convert failed")
}

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	return err
}

// losses counts what rsvg-convert left out of a drawing with exit 0.
type losses struct{ Missing, Broken, Ignored int }

// logReader counts the lines of the log of RSVG_LOG=1, whose texts sources/rsvg-convert-experiments.txt shows.
// It keeps only the start and the end of a line, because a line can hold a whole embedded image.
type logReader struct {
	losses
	line, end []byte
}

const (
	logStart = 40
	// notAllowed follows the address of a stylesheet, which can have any length.
	notAllowed = " not allowed for xml-stylesheet in XML processing instruction"
)

func (r *logReader) Write(data []byte) (int, error) {
	for rest := data; len(rest) > 0; {
		part, after, ended := bytes.Cut(rest, []byte("\n"))
		r.line = append(r.line, part[:min(len(part), logStart-len(r.line))]...)
		r.end = append(r.end, part[max(0, len(part)-len(notAllowed)):]...)
		r.end = append(r.end[:0], r.end[max(0, len(r.end)-len(notAllowed)):]...)
		if ended {
			r.count()
			r.line, r.end = r.line[:0], r.end[:0]
		}
		rest = after
	}
	return len(data), nil
}

func (r *logReader) count() {
	if string(r.end) == notAllowed {
		r.Missing++
		return
	}
	for _, row := range []struct {
		start string
		to    *int
	}{
		{"could not load image ", &r.Missing},
		{"could not acquire ", &r.Missing},
		{"Not loading stylesheet from ", &r.Missing},
		{"Could not load stylesheet from ", &r.Missing},
		{"could not create stylesheet from ", &r.Missing},
		{"reference ", &r.Broken},
		{"circular reference ", &r.Broken},
		{"Invalid rule; ignoring: ", &r.Ignored},
	} {
		if bytes.HasPrefix(r.line, []byte(row.start)) {
			*row.to++
		}
	}
}
