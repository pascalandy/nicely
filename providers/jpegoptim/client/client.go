// Package client runs jpegoptim through sdk/wrap and publishes verified JPEG files.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// MaxPixels and MaxBytes bound the memory of jpegoptim and of the pixel check.
const (
	MaxPixels = 100_000_000
	MaxBytes  = 256_000_000
)

// Mode is the one result that a call asks for.
type Mode int

const (
	Optimize Mode = iota
	Compress
	Strip
	Convert
	Estimate
)

// Client runs jpegoptim with the program requirements of its manifest.
type Client struct{ Manifest []byte }

// Request holds one validated call.
type Request struct {
	Mode                     Mode
	Input, Output            string
	Quality, Size, Threshold string
	Auto, Retry, Progressive bool
	Keep                     []Kind
	DryRun, Force            bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	Before, After                               int64
	Width, Height                               int
	Progressive, Optimized, Verified, Overwrite bool
	Removed                                     int
	RotationLost, ProfileLost, ExtraLost, Sized bool
	// Estimated is false when only execution can know the size.
	Estimated bool
}

var sizeSpec = regexp.MustCompile(`^([1-9][0-9]?%|[1-9][0-9]{0,5})$`)

func percentage(value string) bool {
	n, err := strconv.Atoi(value)
	return value == "" || (err == nil && n >= 0 && n <= 100)
}

func (r Request) validate() error {
	invalid := func(part, path, text string) error {
		return &InvalidError{Part: part, Path: path, Cause: errors.New(text)}
	}
	switch {
	case r.Input == "":
		return invalid("input", "", "input is required")
	case r.Mode != Estimate && r.Output == "":
		return invalid("output", "", "output is required")
	case !percentage(r.Quality) || !percentage(r.Threshold):
		return invalid("settings", "", "quality and threshold must be between 0 and 100")
	case r.Size != "" && !sizeSpec.MatchString(r.Size):
		return invalid("settings", "", "size must be 1 to 999999 kilobytes or 1% to 99%")
	case r.Mode == Compress && (r.Quality == "") == (r.Size == ""):
		return invalid("settings", "", "give one of quality and size")
	}
	return nil
}

// options holds the jpegoptim options of the request.
func (r Request) options() []string {
	if r.Mode == Strip {
		// Force prevents jpegoptim from passing a small input through with its metadata.
		a := []string{"--force", "--strip-all"}
		for _, kind := range r.Keep {
			a = append(a, "--keep-"+string(kind))
		}
		return a
	}
	a := []string{"--strip-none", "--save-extra"}
	if r.Quality != "" {
		a = append(a, "--max="+r.Quality)
	}
	if r.Size != "" {
		a = append(a, "--size="+r.Size)
	}
	if r.Threshold != "" {
		a = append(a, "--threshold="+r.Threshold)
	}
	if r.Auto {
		a = append(a, "--auto-mode")
	}
	if r.Retry {
		a = append(a, "--retry")
	}
	if r.Mode == Convert {
		layout := "--all-normal"
		if r.Progressive {
			layout = "--all-progressive"
		}
		a = append(a, "--force", layout)
	}
	return a
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{Name: "jpegoptim", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest, Input: input}
}

// Run checks the call, then plans, estimates, or publishes its result.
func (c Client) Run(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if err := r.validate(); err != nil {
		return Result{}, err
	}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return Result{}, &InvalidError{Part: "input", Path: r.Input, Cause: err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	overwrite := false
	if r.Mode != Estimate {
		invalid := func(err error) error { return &InvalidError{Part: "output", Path: r.Output, Cause: err} }
		if ext := strings.ToLower(filepath.Ext(r.Output)); !slices.Contains([]string{"", ".jpg", ".jpeg", ".jpe", ".jfif"}, ext) {
			return Result{}, invalid(errors.New("the result is a JPEG"))
		}
		if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
			return Result{}, invalid(err)
		}
		if err := out.Check(); err != nil {
			return Result{}, destination(err, r.Output, invalid(err))
		}
		_, err := os.Lstat(r.Output)
		overwrite = err == nil
	}
	var s source
	var res Result
	inspect := func() error {
		var err error
		if s, err = load(r.Input, MaxBytes); err != nil {
			return err
		}
		got, err := c.probe(ctx, call, r, s)
		if err != nil {
			return err
		}
		res = r.plan(s, got)
		res.Overwrite = overwrite
		return nil
	}
	if r.DryRun || r.Mode == Estimate {
		err := inspect()
		return res, err
	}
	return c.publish(ctx, call, r, out, inspect, &s, &res)
}

// plan describes the result that the probe and the input predict.
func (r Request) plan(s source, got report) Result {
	extra := int64(len(s.photo.trailing))
	res := Result{Before: int64(len(s.raw)), Width: s.photo.width, Height: s.photo.height, Progressive: s.photo.progressive, Optimized: got.optimized}
	res.After = got.before
	if got.optimized {
		res.After = got.after
	}
	if r.Mode != Strip {
		res.After += extra
	}
	// These options compare against the whole file, which the probe did not read.
	res.Estimated = extra == 0 || (r.Size == "" && r.Threshold == "")
	if r.Mode == Strip {
		drops := func(kind Kind) bool { return s.photo.has(kind) && !slices.Contains(r.Keep, kind) }
		res.RotationLost = s.photo.rotated() && drops(Exif)
		res.ProfileLost = drops(ICC)
		res.ExtraLost = extra > 0
	}
	return res
}

// publish reads the input after the guard of the output started. So it also finds a change
// that another program made while jpegoptim still read the input.
func (c Client) publish(ctx context.Context, call provider.Call, r Request, out platform.FileOutput, inspect func() error, s *source, res *Result) (Result, error) {
	produce := func(stage string) error {
		if err := inspect(); err != nil {
			return err
		}
		args := append([]string{"--csv", "--stdout"}, r.options()...)
		ended, problem, err := wrap.StreamFile(ctx, call, c.program(r.Input, append(args, platform.FileArg(s.path))), stage)
		if problem != nil {
			return &WrapError{*problem}
		}
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			return &WrapError{ended.Failed()}
		}
		got, rejected, err := readReport(ended.Stderr)
		if err != nil || rejected || got.before != res.Before {
			return &WrapError{ended.Malformed()}
		}
		res.Optimized = got.optimized
		return dropSecondEnd(stage, s.photo.trailing)
	}
	verify := func(staged io.Reader) error {
		raw, err := io.ReadAll(staged)
		if err != nil {
			return err
		}
		p, verified, err := r.checkOutput(s.raw, s.photo, raw)
		res.Progressive, res.Verified = p.progressive, verified
		res.Removed = len(tracked(s.photo, always)) - len(tracked(p, always))
		return err
	}
	size, err := out.Publish(produce, verify)
	if err != nil {
		return Result{}, destination(err, r.Output, err)
	}
	res.After = size
	res.Sized = r.reached(size, res.Before)
	return *res, nil
}

func always(Kind) bool { return true }

// reached reports whether the file is at most the requested size.
func (r Request) reached(size, before int64) bool {
	percent, relative := strings.CutSuffix(r.Size, "%")
	n, err := strconv.ParseInt(percent, 10, 64)
	if err != nil {
		return false
	}
	if relative {
		return size*100 <= before*n
	}
	return size <= n*1024
}
