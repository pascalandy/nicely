// Package client runs cjxl through sdk/wrap, and checks each output with djxl before publication.
package client

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares cjxl and djxl.
type Client struct{ Manifest []byte }

// Tuning holds the encoder parameters as the caller wrote them. An empty value keeps the default.
type Tuning struct{ Distance, Quality, Effort, AlphaDistance string }

// Request describes one encode or one JPEG transcode.
type Request struct {
	Input, Output string
	Tuning        Tuning
	Progressive   bool
	DryRun, Force bool
}

// Result describes a published file, or the plan of a dry run.
type Result struct {
	Input, Output                             string
	Bytes, InputBytes                         int64
	Width, Height, Channels, BitDepth, Frames int
	LosslessVerified, Overwrite               bool
}

func (t Tuning) args(m media) ([]string, error) {
	if t.Distance != "" && t.Quality != "" {
		return nil, errors.New("distance and quality exclude each other")
	}
	var args []string
	for _, p := range []struct {
		value, option string
		low, high     float64
	}{
		{t.Distance, "--distance", 0, 25},
		{t.Quality, "--quality", 0, 100},
		{t.Effort, "--effort", 1, 10},
		{t.AlphaDistance, "--alpha_distance", 0, 25},
	} {
		if p.value == "" {
			continue
		}
		n, err := strconv.ParseFloat(p.value, 64)
		if err != nil || !(n >= p.low && n <= p.high) {
			return nil, fmt.Errorf("%s must be from %g to %g", p.option, p.low, p.high)
		}
		args = append(args, p.option+"="+strconv.FormatFloat(n, 'f', -1, 64))
	}
	if m.format == formatJPEG {
		args = append(args, "--lossless_jpeg=0")
		if t.Distance == "" && t.Quality == "" {
			// cjxl would store the pixels of a JPEG losslessly, in a larger file than the JPEG.
			args = append(args, "--distance=1")
		}
	}
	return args, nil
}

func (t Tuning) lossless() bool {
	zero := func(s string) bool { n, err := strconv.ParseFloat(s, 64); return err == nil && n == 0 }
	full, err := strconv.ParseFloat(t.Quality, 64)
	return (zero(t.Distance) || err == nil && full == 100) && (t.AlphaDistance == "" || zero(t.AlphaDistance))
}

func (c Client) program(name, input string, args []string) wrap.Program {
	return wrap.Program{Name: name, Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest, Input: input}
}

// decoder finds djxl beside cjxl first, because one package installs both.
func (c Client) decoder(input, encoder string, args []string, stdout io.Writer) wrap.Program {
	p := c.program("djxl", input, args)
	p.Stdout = stdout
	if real, err := filepath.EvalSymlinks(encoder); err == nil {
		dir := filepath.Dir(real)
		if info, err := os.Stat(filepath.Join(dir, "djxl")); err == nil && info.Mode().IsRegular() {
			p.Env["PATH"] = dir + string(os.PathListSeparator) + os.Getenv("PATH")
		}
	}
	return p
}

func exec(ctx context.Context, call provider.Call, p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return wrap.Ended{}, &WrapError{Outcome: *problem}
	}
	return ended, nil
}

func (c Client) check(ctx context.Context, call provider.Call, p wrap.Program) (string, error) {
	found, problem := wrap.Check(ctx, call, p)
	if problem != nil {
		return "", &WrapError{Outcome: *problem}
	}
	return found.Path, nil
}

func checkInput(path string) (media, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return media{}, &InvalidError{err}
	}
	return inspect(path)
}

// verifier checks the staged file with djxl and completes the result.
type verifier func(encoder, stage string, res *Result) error

// Encode writes the pixels of one image as JPEG XL.
func (c Client) Encode(ctx context.Context, call provider.Call, r Request) (Result, error) {
	m, err := checkInput(r.Input)
	if err != nil {
		return Result{}, err
	}
	args, err := r.Tuning.args(m)
	if err != nil {
		return Result{}, &InvalidError{err}
	}
	if r.Progressive {
		args = append(args, "--progressive")
	}
	return c.write(ctx, call, r, args, func(encoder, stage string, res *Result) error {
		var want image.Image
		if m.comparable && r.Tuning.lossless() {
			// A PNG that only cjxl can read stays unverified, and the answer says so.
			if source, err := readPNG(r.Input); err == nil {
				want = source
			}
		}
		info, err := c.decode(ctx, call, r.Input, encoder, stage, want)
		if err != nil {
			return err
		}
		if err := m.matches(info); err != nil {
			return err
		}
		res.set(info)
		res.LosslessVerified = want != nil
		return nil
	})
}

// Transcode stores one JPEG losslessly, so that djxl can rebuild the same file.
func (c Client) Transcode(ctx context.Context, call provider.Call, r Request) (Result, error) {
	m, err := checkInput(r.Input)
	if err != nil {
		return Result{}, err
	}
	if m.format != formatJPEG {
		return Result{}, &InvalidMediaError{Path: r.Input}
	}
	return c.write(ctx, call, r, []string{"--lossless_jpeg=1"}, func(encoder, stage string, res *Result) error {
		size, err := c.rebuild(ctx, call, r.Input, encoder, stage)
		if err != nil {
			return err
		}
		res.Width, res.Height, res.InputBytes, res.LosslessVerified = m.width, m.height, size, true
		return nil
	})
}

// matches compares the decoded size with the size in the input. An orientation in the metadata
// can swap the two sides.
func (m media) matches(info decoded) error {
	if m.format == formatOther || m.width == info.width && m.height == info.height || m.width == info.height && m.height == info.width {
		return nil
	}
	return fmt.Errorf("decoded %dx%d from an input of %dx%d", info.width, info.height, m.width, m.height)
}

func (r *Result) set(info decoded) {
	r.Width, r.Height, r.Channels, r.BitDepth, r.Frames = info.width, info.height, info.channels, info.bitDepth, info.frames
}

func (c Client) write(ctx context.Context, call provider.Call, r Request, args []string, verify verifier) (Result, error) {
	if r.Output == "" {
		return Result{}, &InvalidError{errors.New("output is required")}
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return Result{}, &InvalidError{err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		// With Force, an occupied path that stays refused is a folder or a link.
		if errors.Is(err, fs.ErrExist) && !r.Force || errors.Is(err, platform.ErrOutputChanged) {
			return Result{}, mapOutput(r.Output, err)
		}
		return Result{}, &InvalidError{err}
	}
	res := Result{Input: r.Input, Output: r.Output}
	if _, err := os.Lstat(r.Output); err == nil {
		res.Overwrite = r.Force
	}
	encoder, err := c.check(ctx, call, c.program("cjxl", r.Input, nil))
	if err != nil {
		return Result{}, err
	}
	if _, err := c.check(ctx, call, c.decoder(r.Input, encoder, nil, nil)); err != nil {
		return Result{}, err
	}
	run := func(words ...string) error {
		ended, err := exec(ctx, call, c.program("cjxl", r.Input, append(append([]string{}, args...), words...)))
		if err == nil && ended.Exit != 0 {
			err = mapStderr(r.Input, ended.Stderr)
		}
		return err
	}
	if r.DryRun {
		// The encoder reads the whole input and writes no file, so it finds what a run refuses.
		// The last effort wins, and the fastest one is enough.
		return res, run("--effort=1", "--disable_output", platform.FileArg(r.Input))
	}
	res.Bytes, err = out.Publish(func(stage string) error {
		if err := run(platform.FileArg(r.Input), platform.FileArg(stage)); err != nil {
			return err
		}
		return verify(encoder, stage, &res)
	}, checkSignature)
	if err != nil {
		return Result{}, mapOutput(r.Output, err)
	}
	return res, nil
}

// Benchmark encodes one image reps times, and reports the measure without an output file.
func (c Client) Benchmark(ctx context.Context, call provider.Call, input, reps string, t Tuning) (Measure, error) {
	n := 1
	if reps != "" {
		var err error
		if n, err = strconv.Atoi(reps); err != nil || n < 1 || n > 1000 {
			return Measure{}, &InvalidError{errors.New("reps must be from 1 to 1000")}
		}
	}
	m, err := checkInput(input)
	if err != nil {
		return Measure{}, err
	}
	args, err := t.args(m)
	if err != nil {
		return Measure{}, &InvalidError{err}
	}
	args = append(args, "--disable_output", "--num_reps="+strconv.Itoa(n), platform.FileArg(input))
	ended, err := exec(ctx, call, c.program("cjxl", input, args))
	if err != nil {
		return Measure{}, err
	}
	if ended.Exit != 0 {
		return Measure{}, mapStderr(input, ended.Stderr)
	}
	measure, err := parseMeasure(ended.Stderr, n)
	measure.Input = input
	return measure, err
}
