package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	CodeInputInvalid   contract.Code = "LIBHEIF_INPUT_INVALID"
	CodePartMissing    contract.Code = "LIBHEIF_PART_MISSING"
	CodeDecoderMissing contract.Code = "LIBHEIF_DECODER_MISSING"
	CodeOutputConflict contract.Code = "LIBHEIF_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that the SDK or the caller already decided, such as PREREQ_MISSING.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "decided outcome" }

// InvalidError reports a refused option or path. Hint ends a catalog ID.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

// ImageError reports a file that heif-dec cannot decode. Cause ends a catalog ID.
type ImageError struct{ Path, Cause string }

func (e *ImageError) Error() string { return "bad HEIF file: " + e.Path }

// PartError reports a file without the part that the command extracts. Verb ends a catalog ID.
type PartError struct{ Path, Verb string }

func (e *PartError) Error() string { return "no such part: " + e.Path }

// DecoderError reports that no installed decoder fits the file or the choice of the caller.
type DecoderError struct{ Path string }

func (e *DecoderError) Error() string { return "no decoder for " + e.Path }

// OverwriteRequiredError reports an occupied output that the caller did not allow to replace.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output exists: " + e.Path }

// ConflictError reports an output that another program changed during the publication.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed: " + e.Path }

func invalid(hint, format string, args ...any) error {
	return &InvalidError{hint, fmt.Sprintf(format, args...)}
}

// losses counts what heif-dec reports on stderr with exit 0.
type losses struct{ Metadata, Warnings int }

// stderrRows holds texts of the two files sources/heif-dec-*runs.txt and of sources/libheif-messages.txt.
// The first row that fits wins, so a narrow cause stands before a wide one.
var stderrRows = []struct{ text, cause string }{
	{"No decoder with that ID found", "decoder"},
	{"No decoding plugin installed for this compression format", "decoder"},
	{"Support for this compression format has not been built in", "decoder"},
	{"Unsupported codec", "decoder"},
	{"Security limit exceeded", "limit"},
	{"File contains no image sequence", "part"},
	{"Image dimension is too large for WEBP", "side"},
	{"Maximum supported image dimension is", "side"},
	{"Invalid EXIF metadata", "exif"},
	{"Input file does not appear to start with a valid box length", "kind"},
	{"Input file is not a supported format", "kind"},
	{"File doesn't contain any images", "kind"},
	{"Unsupported feature: ", "feature"},
	{"Invalid input: ", "damaged"},
	{"Decoder plugin generated an error: ", "damaged"},
}

// lossRows holds the lines of sources/libheif-messages.txt on metadata that the image lost. A JPEG file is then not written at all.
var lossRows = []string{"Invalid EXIF data", "Invalid ICC profile", "XMP data too large"}

// damageRows starts the warnings of an exit 0 whose image lacks a part.
var damageRows = []string{"Warning: Invalid input: ", "Warning: Decoder plugin generated an error: "}

func mapStderr(input, format string, ended wrap.Ended) (losses, error) {
	text := string(ended.Stderr)
	var lost losses
	for line := range strings.Lines(text) {
		for _, start := range damageRows {
			if ended.Exit == 0 && strings.HasPrefix(line, start) {
				return lost, &ImageError{input, "damaged"}
			}
		}
		if strings.HasPrefix(line, "Warning: ") {
			lost.Warnings++
		}
		for _, start := range lossRows {
			if strings.HasPrefix(line, start) {
				lost.Metadata++
			}
		}
	}
	// heif-dec exits 0 after a file that it could not write.
	unwritten := strings.Contains(text, "could not write ")
	if ended.Exit == 0 && !unwritten {
		return lost, nil
	}
	if unwritten && format == "jpeg" && strings.Contains(text, "Invalid EXIF data") {
		return lost, &ImageError{input, "exif"}
	}
	for _, row := range stderrRows {
		if !strings.Contains(text, row.text) {
			continue
		}
		switch row.cause {
		case "decoder":
			return lost, &DecoderError{input}
		case "part":
			return lost, &PartError{input, "frames"}
		case "side":
			return lost, invalid("side", "the image is too large for the format %s", format)
		}
		return lost, &ImageError{input, row.cause}
	}
	return lost, errors.New("heif-dec failed")
}

// mapOutput reads an error of the publication. After a first published file, only a conflict tells the truth.
func mapOutput(path string, err error, partial bool) error {
	switch {
	case errors.Is(err, platform.ErrOutputChanged), partial && errors.Is(err, fs.ErrExist):
		return &ConflictError{path}
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{path}
	}
	// The path was free or a file before the publication, so a folder there is new.
	if info, statErr := os.Stat(path); statErr == nil && info.IsDir() {
		return &ConflictError{path}
	}
	return err
}
