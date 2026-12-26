package client

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own error codes, which the manifest declares.
const (
	CodeImageInvalid   contract.Code = "GIFSKI_IMAGE_INVALID"
	CodeImageAnimated  contract.Code = "GIFSKI_IMAGE_ANIMATED"
	CodeSizeMismatch   contract.Code = "GIFSKI_SIZE_MISMATCH"
	CodeVideoInvalid   contract.Code = "GIFSKI_VIDEO_INVALID"
	CodeVideoRotated   contract.Code = "GIFSKI_VIDEO_ROTATED"
	CodeOutputConflict contract.Code = "GIFSKI_OUTPUT_CONFLICT"
)

// WrapError carries an outcome that sdk/wrap already made, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "gifski prerequisite or process outcome" }

// InvalidError reports an argument or a flag that the caller must change. Hint ends a key of the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Detail }

func invalid(hint, format string, values ...any) error {
	return &InvalidError{Hint: hint, Detail: fmt.Sprintf(format, values...)}
}

// InputError reports an input file whose content does not suit the command.
type InputError struct {
	Code contract.Code
	Path string
}

func (e *InputError) Error() string { return string(e.Code) + ": " + e.Path }

// Part ends the catalog keys of the error.
func (e *InputError) Part() string {
	return map[contract.Code]string{
		CodeImageInvalid: "image", CodeImageAnimated: "animated", CodeSizeMismatch: "size", CodeVideoInvalid: "video",
		CodeVideoRotated: "rotated",
	}[e.Code]
}

// OverwriteRequiredError reports an occupied output without authorization.
type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

// ConflictError reports an output that changed while gifski ran.
type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

func mapOutput(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &ConflictError{Path: path}
	default:
		return err
	}
}

// imageError starts the line that names a refused image.
// Source: sources/gifski-damage.txt, section Damaged and unsuitable input.
const imageError = "error: Can't load "

// videoErrors match the last line of a refused video. The sources are sources/gifski-damage.txt,
// sources/gifski-probe.txt, and the sections Y4M color formats and Images as a video of sources/gifski-video.txt.
var videoErrors = regexp.MustCompile(`(?m)^error: (?:` + strings.Join([]string{
	`The file has no video tracks$`,
	`Unable to open video file .*: Invalid data found when processing input$`,
	`Invalid data found when processing input$`,
	`ffmpeg format error$`,
	`Found no usable frames to encode$`,
	`Only a single image file was given as an input\.`,
	`Error parsing y4m header$`,
	`y4m contains invalid data: `,
	`unexpected end of file$`,
	`image truncated$`,
	`invalid code in LZW stream$`,
	`invalid minimal code size$`,
	`unknown block type encountered$`,
	`unknown extension block encountered$`,
	`control extension has wrong length$`,
}, "|") + `)`)

// damage matches what the libraries of FFmpeg report when a part of a video is lost, also with exit 0.
// The source is sources/gifski-damage.txt, section Damaged video that a decoder of FFmpeg reads in part.
var damage = regexp.MustCompile(`(?m)^\[[^\]\n]+\] (?:` + strings.Join([]string{
	`File ended prematurely`,
	`Packet corrupt `,
	`stream [0-9]+, offset 0x[0-9a-f]+: partial file`,
	`Error at MB: `,
	`concealing [0-9]+ DC, `,
	`Invalid NAL unit size `,
}, "|") + `)`)

// mapEnd reads the end of gifski. It gives nil only for an exit of 0 without a report of damage.
func (r Request) mapEnd(exit int, stderr []byte) error {
	if exit == 0 && (!r.Video || !damage.Match(stderr)) {
		return nil
	}
	if r.Video {
		if damage.Match(stderr) || videoErrors.Match(stderr) {
			return &InputError{Code: CodeVideoInvalid, Path: r.Inputs[0]}
		}
		return fmt.Errorf("gifski failed with exit %d", exit)
	}
	for _, path := range r.Inputs {
		if strings.Contains("\n"+string(stderr), "\n"+imageError+platform.FileArg(path)+": ") {
			return &InputError{Code: CodeImageInvalid, Path: path}
		}
	}
	return fmt.Errorf("gifski failed with exit %d", exit)
}
