// Package client runs avifenc through sdk/wrap and publishes verified AVIF files.
package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Mode is the one result that avifenc gives for a call.
type Mode int

const (
	Still Mode = iota
	Grid
	Progressive
	Layered
)

type (
	Client  struct{ Manifest []byte }
	Request struct {
		Mode                                             Mode
		Inputs                                           []string
		Output, Grid                                     string
		Quality, AlphaQuality, Speed, Depth, YUV, Target string
		Lossless, DryRun, Force                          bool
	}
)

type Result struct {
	Inputs           []string
	Output           string
	Bytes            int64
	Width            int
	Height           int
	BitDepth         int
	Frames           int
	LosslessVerified bool
	Overwrite        bool
}

type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "avifenc prerequisite or process failure" }

type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

// InvalidMediaError reports an input that avifenc cannot read. avifenc does not name it on every failure.
type InvalidMediaError struct{}

func (e *InvalidMediaError) Error() string { return "avifenc could not read an input image" }

// InvalidGridError reports a grid whose cells are too small for the image.
type InvalidGridError struct{ Grid string }

func (e *InvalidGridError) Error() string { return "avifenc cannot split the image into " + e.Grid }

type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

var gridSpec = regexp.MustCompile(`^[1-9][0-9]*x[1-9][0-9]*$`)

func (r Request) validate() error {
	switch r.Mode {
	case Layered:
		if n := len(r.Inputs); n < 2 || n > 4 {
			return fmt.Errorf("a layered AVIF takes 2 to 4 layers")
		}
	default:
		if len(r.Inputs) != 1 {
			return fmt.Errorf("one input image is required")
		}
	}
	if r.Mode == Grid && !gridSpec.MatchString(r.Grid) {
		return fmt.Errorf("grid must be COLUMNSxROWS with positive whole numbers")
	}
	if r.Mode != Still {
		return nil
	}
	if err := ranged(r.Quality, "quality", 0, 100); err != nil {
		return err
	}
	if err := ranged(r.AlphaQuality, "alpha quality", 0, 100); err != nil {
		return err
	}
	if err := ranged(r.Speed, "speed", 0, 10); err != nil {
		return err
	}
	if r.Depth != "" && r.Depth != "8" && r.Depth != "10" && r.Depth != "12" {
		return fmt.Errorf("depth must be 8, 10, or 12")
	}
	if r.YUV != "" && !contains([]string{"auto", "444", "422", "420", "400"}, r.YUV) {
		return fmt.Errorf("yuv must be auto, 444, 422, 420, or 400")
	}
	if r.Target != "" {
		if n, err := strconv.Atoi(r.Target); err != nil || n < 1 {
			return fmt.Errorf("target size must be a positive number of bytes")
		}
		if r.Quality != "" || r.AlphaQuality != "" || r.Lossless {
			return fmt.Errorf("target size cannot combine with quality, alpha quality, or lossless")
		}
	}
	if r.Lossless && r.Quality != "" && r.Quality != "100" {
		return fmt.Errorf("lossless accepts only quality 100")
	}
	return nil
}

func ranged(value, name string, low, high int) error {
	if value == "" {
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return fmt.Errorf("%s must be between %d and %d", name, low, high)
	}
	return nil
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

// args holds the options of the call, then its inputs, in the order that avifenc reads them.
func (r Request) args() []string {
	var a []string
	switch r.Mode {
	case Grid:
		a = append(a, "--grid", r.Grid)
	case Progressive:
		a = append(a, "--progressive")
	case Layered:
		a = append(a, "--layered")
	default:
		if r.Quality != "" {
			a = append(a, "-q", r.Quality)
		}
		if r.AlphaQuality != "" {
			a = append(a, "--qalpha", r.AlphaQuality)
		}
		if r.Speed != "" {
			a = append(a, "-s", r.Speed)
		}
		if r.Lossless {
			a = append(a, "-l")
		}
		if r.Depth != "" {
			a = append(a, "-d", r.Depth)
		}
		if r.YUV != "" {
			a = append(a, "-y", r.YUV)
		}
		if r.Target != "" {
			a = append(a, "--target-size", r.Target)
		}
	}
	for _, in := range r.Inputs {
		a = append(a, platform.FileArg(in))
	}
	return a
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "avifenc",
		Args: args,
		// avifenc prints its progress on stdout, and reports failures on stderr,
		// which the patterns of the error map read in English.
		Env:           map[string]string{"LC_ALL": "C"},
		DiscardStdout: true,
		Manifest:      c.Manifest,
		Input:         input,
	}
}

func (c Client) decoderProgram(input, encPath string) wrap.Program {
	env := map[string]string{"LC_ALL": "C"}
	if dir := siblingAVIFDecDir(encPath); dir != "" {
		if cur := os.Getenv("PATH"); cur != "" {
			env["PATH"] = dir + string(os.PathListSeparator) + cur
		} else {
			env["PATH"] = dir
		}
	}
	return wrap.Program{
		Name:     "avifdec",
		Env:      env,
		Manifest: c.Manifest,
		Input:    input,
	}
}

func (c Client) run(ctx context.Context, call provider.Call, input string, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &WrapError{Outcome: *problem}
	}
	return ended, nil
}

func isClientError(err error) bool {
	var wrapErr *WrapError
	var overwrite *OverwriteRequiredError
	var conflict *ConflictError
	var media *InvalidMediaError
	var grid *InvalidGridError
	var invalid *InvalidError
	return errors.As(err, &wrapErr) || errors.As(err, &overwrite) || errors.As(err, &conflict) ||
		errors.As(err, &media) || errors.As(err, &grid) || errors.As(err, &invalid)
}

// Convert checks the call, runs avifenc into a private stage, and publishes the verified AVIF.
func (c Client) Convert(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if err := r.validate(); err != nil {
		return Result{}, &InvalidError{err}
	}
	for _, in := range r.Inputs {
		if err := platform.CheckRegularInput(in); err != nil {
			return Result{}, &InvalidError{err}
		}
		if err := platform.CheckDistinctPaths(in, r.Output); err != nil {
			return Result{}, &InvalidError{err}
		}
	}
	if r.Output == "" {
		return Result{}, &InvalidError{fmt.Errorf("output is required")}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		switch {
		case errors.Is(err, fs.ErrExist):
			return Result{}, &OverwriteRequiredError{Path: r.Output}
		case errors.Is(err, platform.ErrOutputChanged):
			return Result{}, &ConflictError{Path: r.Output}
		default:
			return Result{}, &InvalidError{err}
		}
	}
	_, statErr := os.Lstat(r.Output)
	overwrite := statErr == nil && r.Force
	foundEnc, problem := wrap.Check(ctx, call, c.program(r.Inputs[0], nil))
	if problem != nil {
		return Result{}, &WrapError{Outcome: *problem}
	}
	foundDec, problem := wrap.Check(ctx, call, c.decoderProgram(r.Inputs[0], foundEnc.Path))
	if problem != nil {
		return Result{}, &WrapError{Outcome: *problem}
	}
	if r.DryRun {
		return Result{Inputs: r.Inputs, Output: r.Output, Overwrite: overwrite}, nil
	}
	args := r.args()
	var decoded DecodedInfo
	produce := func(stage string) error {
		ended, err := c.run(ctx, call, r.Inputs[0], append(append([]string{}, args...), platform.FileArg(stage)))
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			stderr := string(ended.Stderr)
			switch {
			case strings.Contains(stderr, "Couldn't read unknown file"),
				strings.Contains(stderr, "Unrecognized file format"),
				strings.Contains(stderr, "Error reading PNG"):
				return &InvalidMediaError{}
			case strings.Contains(stderr, "There are too many cells"):
				return &InvalidGridError{Grid: r.Grid}
			}
			return fmt.Errorf("avifenc exited %d: %s", ended.Exit, strings.TrimSpace(stderr))
		}
		if err := verifyFileAVIF(stage); err != nil {
			return err
		}
		info, err := verifyDecoded(ctx, foundDec.Path, stage, r)
		if err != nil {
			return err
		}
		decoded = info
		return nil
	}
	size, err := out.Publish(produce, VerifyAVIF)
	if err != nil {
		if isClientError(err) {
			return Result{}, err
		}
		switch {
		case errors.Is(err, fs.ErrExist):
			return Result{}, &OverwriteRequiredError{Path: r.Output}
		case errors.Is(err, platform.ErrOutputChanged):
			return Result{}, &ConflictError{Path: r.Output}
		default:
			return Result{}, err
		}
	}
	return Result{
		Inputs:           r.Inputs,
		Output:           r.Output,
		Bytes:            size,
		Width:            decoded.Width,
		Height:           decoded.Height,
		BitDepth:         decoded.BitDepth,
		Frames:           decoded.Frames,
		LosslessVerified: decoded.LosslessVerified,
		Overwrite:        overwrite,
	}, nil
}
