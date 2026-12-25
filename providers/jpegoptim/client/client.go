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
	switch {
	case r.Input == "":
		return errors.New("input is required")
	case r.Mode != Estimate && r.Output == "":
		return errors.New("output is required")
	case !percentage(r.Quality) || !percentage(r.Threshold):
		return errors.New("quality and threshold must be between 0 and 100")
	case r.Size != "" && !sizeSpec.MatchString(r.Size):
		return errors.New("size must be 1 to 999999 kilobytes or 1% to 99%")
	case r.Mode == Compress && (r.Quality == "") == (r.Size == ""):
		return errors.New("give one of quality and size")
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

// source is the input that preparation read and jpegoptim accepted.
type source struct {
	raw   []byte
	photo photo
	// path has no symlink, because jpegoptim skips one with exit 0.
	path string
}

func load(input string) (source, error) {
	path, err := filepath.EvalSymlinks(input)
	if err != nil {
		return source{}, &InvalidError{err}
	}
	f, err := os.Open(path)
	if err != nil {
		return source{}, &InvalidError{err}
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return source{}, err
	}
	if len(raw) > MaxBytes {
		return source{}, &TooLargeError{input}
	}
	p, err := parse(raw)
	if p.width*p.height > MaxPixels {
		return source{}, &TooLargeError{input}
	}
	if err != nil {
		return source{}, &InputError{input}
	}
	return source{raw: raw, photo: p, path: path}, nil
}

// probe asks jpegoptim to decode the first image without writing a result.
// Data after that image counts as damage for --nofix, so a copy leaves it out.
func (c Client) probe(ctx context.Context, call provider.Call, r Request, s source) (report, error) {
	path := s.path
	if len(s.photo.trailing) > 0 {
		dir, err := os.MkdirTemp("", "ncly-jpegoptim-")
		if err != nil {
			return report{}, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path = filepath.Join(dir, "primary.jpg")
		if err := os.WriteFile(path, s.raw[:s.photo.primary], 0o600); err != nil {
			return report{}, err
		}
	}
	// A lossy decode can count the end marker of a valid image as damage.
	// So the lossless decode of the same data finds damage for every mode.
	lossless := r
	lossless.Quality, lossless.Size, lossless.Retry = "", "", false
	got, err := c.report(ctx, call, r.Input, path, append([]string{"--nofix"}, lossless.options()...))
	if err == nil && r.Mode == Compress {
		got, err = c.report(ctx, call, r.Input, path, r.options())
	}
	if err == nil && got.before != int64(s.photo.primary) {
		return report{}, errReport
	}
	return got, err
}

// report runs jpegoptim without a result file and reads its report of path.
func (c Client) report(ctx context.Context, call provider.Call, input, path string, options []string) (report, error) {
	args := append([]string{"--csv", "--noaction"}, options...)
	ended, problem := wrap.Exec(ctx, call, c.program(input, append(args, platform.FileArg(path))))
	if problem != nil {
		return report{}, &WrapError{*problem}
	}
	got, rejected, err := readReport(ended.Stdout)
	switch {
	case ended.Exit == 1 && rejected:
		return report{}, &InputError{input}
	case ended.Exit != 0 || rejected:
		return report{}, &WrapError{ended.Failed()}
	case err != nil:
		return report{}, &WrapError{ended.Malformed()}
	}
	return got, nil
}

// Run checks the call, then plans, estimates, or publishes its result.
func (c Client) Run(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if err := r.validate(); err != nil {
		return Result{}, &InvalidError{err}
	}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return Result{}, &InvalidError{err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	overwrite := false
	if r.Mode != Estimate {
		if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
			return Result{}, &InvalidError{err}
		}
		if err := out.Check(); err != nil {
			return Result{}, destination(err, r.Output, &InvalidError{err})
		}
		_, err := os.Lstat(r.Output)
		overwrite = err == nil
	}
	if _, problem := wrap.Check(ctx, call, c.program(r.Input, nil)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	s, err := load(r.Input)
	if err != nil {
		return Result{}, err
	}
	got, err := c.probe(ctx, call, r, s)
	if err != nil {
		return Result{}, err
	}
	res := r.plan(s, got)
	res.Overwrite = overwrite
	if r.DryRun || r.Mode == Estimate {
		return res, nil
	}
	return c.publish(ctx, call, r, s, out, res)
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

func (c Client) publish(ctx context.Context, call provider.Call, r Request, s source, out platform.FileOutput, res Result) (Result, error) {
	produce := func(stage string) error {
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
	return res, nil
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
