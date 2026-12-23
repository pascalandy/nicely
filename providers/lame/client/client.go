// Package client runs LAME through sdk/wrap and publishes verified media files.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type (
	Client  struct{ Manifest []byte }
	Request struct {
		Input, Output    string
		Decode           bool
		Quality, Bitrate string
		DryRun, Force    bool
	}
)

type Result struct {
	Input, Output string
	Bytes         int64
	Overwrite     bool
}

type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "LAME prerequisite or process failure" }

type OverwriteRequiredError struct{ Path string }

func (e *OverwriteRequiredError) Error() string { return "output already exists: " + e.Path }

type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output changed during publication: " + e.Path }

type InvalidMediaError struct{ Path string }

func (e *InvalidMediaError) Error() string { return "LAME could not initialize input: " + e.Path }

type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "lame",
		Args: args,
		Env: map[string]string{
			"LC_ALL":  "C",
			"LAMEOPT": "",
		},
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
	var invalidMedia *InvalidMediaError
	var invalid *InvalidError
	return errors.As(err, &wrapErr) || errors.As(err, &overwrite) || errors.As(err, &conflict) ||
		errors.As(err, &invalidMedia) || errors.As(err, &invalid)
}

func (c Client) Convert(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if !r.Decode && r.Quality != "" && r.Bitrate != "" {
		return Result{}, &InvalidError{fmt.Errorf("quality and bitrate cannot be combined")}
	}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return Result{}, &InvalidError{err}
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return Result{}, &InvalidError{err}
	}
	if r.Quality != "" {
		n, e := strconv.ParseFloat(r.Quality, 64)
		if e != nil || n < 0 || n > 9.999 {
			return Result{}, &InvalidError{fmt.Errorf("quality must be between 0 and 9.999")}
		}
	}
	if r.Bitrate != "" {
		n, e := strconv.Atoi(r.Bitrate)
		if e != nil || n < 8 || n > 320 {
			return Result{}, &InvalidError{fmt.Errorf("bitrate must be between 8 and 320")}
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
	if _, problem := wrap.Check(ctx, call, c.program(r.Input, nil)); problem != nil {
		return Result{}, &WrapError{Outcome: *problem}
	}
	if r.DryRun {
		return Result{Input: r.Input, Output: r.Output, Overwrite: overwrite}, nil
	}
	var (
		inWAV *WAVInfo
		inMP3 MP3Info
	)
	if r.Decode {
		parsed, err := ParseMP3File(r.Input)
		if err != nil {
			return Result{}, &InvalidMediaError{Path: r.Input}
		}
		inMP3 = parsed
	} else {
		wav, err := ValidateEncodeInput(r.Input)
		if err != nil {
			return Result{}, err
		}
		inWAV = wav
	}
	args := []string{"--quiet"}
	if r.Decode {
		args = append(args, "--decode", "--mp3input")
	} else if r.Quality != "" {
		args = append(args, "-V", r.Quality)
	} else if r.Bitrate != "" {
		args = append(args, "-b", r.Bitrate)
	}
	args = append(args, platform.FileArg(r.Input))
	produce := func(stage string) error {
		a := append(append([]string{}, args...), platform.FileArg(stage))
		ended, err := c.run(ctx, call, r.Input, a)
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			stderr := string(ended.Stderr)
			if strings.Contains(stderr, "Can't init infile") || strings.Contains(stderr, "Unsupported data format") {
				return &InvalidMediaError{Path: r.Input}
			}
			return fmt.Errorf("LAME exited %d: %s", ended.Exit, strings.TrimSpace(stderr))
		}
		if r.Decode {
			return VerifyDecodedWAV(stage, inMP3)
		}
		return VerifyEncodedMP3(stage, inWAV)
	}
	verify := func(rd io.Reader) error {
		head := make([]byte, 12)
		n, err := io.ReadFull(rd, head)
		if err != nil || n < 4 {
			return fmt.Errorf("incomplete audio output")
		}
		if r.Decode {
			if n != len(head) || string(head[:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
				return fmt.Errorf("invalid WAV output")
			}
		} else if string(head[:3]) != "ID3" && (head[0] != 0xff || head[1]&0xe0 != 0xe0) {
			return fmt.Errorf("invalid MP3 output")
		}
		_, err = io.Copy(io.Discard, rd)
		return err
	}
	size, err := out.Publish(produce, verify)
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
	return Result{Input: r.Input, Output: r.Output, Bytes: size, Overwrite: overwrite}, nil
}

type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (c Client) Genres(ctx context.Context, call provider.Call) ([]Genre, error) {
	ended, err := c.run(ctx, call, "", []string{"--genre-list"})
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, fmt.Errorf("LAME genre list failed")
	}
	return ParseGenreList(ended.Stderr)
}
