// Package client invokes the WebP tools on local images.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client supplies program requirements for direct calls.
type Client struct{ Manifest []byte }

// Request selects the output format and publication policy.
type Request struct {
	Input, Output       string
	Dump, DryRun, Force bool
}

// Result describes a published file or a planned write.
type Result struct {
	Input, Output string
	Bytes         int64
	Overwrite     bool
}

func (c Client) program(name, input string, args ...string) wrap.Program {
	return wrap.Program{Name: name, Input: input, Manifest: c.Manifest, Args: args, Env: map[string]string{"LC_ALL": "C"}}
}

func (c Client) run(ctx context.Context, call provider.Call, input string, args ...string) ([]byte, error) {
	p := c.program("cwebp", input, append(args, platform.FileArg(input))...)
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &WrapError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return nil, mapStderr(input, ended.Stderr)
	}
	return ended.Stderr, nil
}

// Write keeps both the WebP and planar dump private until verified.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	var flags map[string]string
	if !r.Dump {
		flags = call.Flags
	}
	args, err := prepare(r.Input, flags)
	if err != nil {
		return Result{}, err
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return Result{}, &InvalidError{err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) && !r.Force {
			return Result{}, mapOutput(r.Output, err)
		}
		return Result{}, &InvalidError{err}
	}
	res := Result{Input: r.Input, Output: r.Output}
	_, statErr := os.Lstat(r.Output)
	res.Overwrite = statErr == nil && r.Force
	for _, name := range []string{"cwebp", "dwebp"} {
		if name == "dwebp" && r.Dump {
			continue
		}
		if _, problem := wrap.Check(ctx, call, c.program(name, r.Input)); problem != nil {
			return Result{}, &WrapError{Outcome: *problem}
		}
	}
	if r.DryRun {
		_, err := c.run(ctx, call, r.Input, args...)
		return res, err
	}
	option := "-o"
	if r.Dump {
		option = "-d"
	}
	var width, height int
	var alpha bool
	res.Bytes, err = out.Publish(func(stage string) error {
		log, err := c.run(ctx, call, r.Input, append(args, option, platform.FileArg(stage))...)
		if err != nil {
			return err
		}
		width, height, err = dimensions(log)
		alpha = bytes.Contains(log, []byte(" (with alpha)"))
		if err != nil || r.Dump {
			return err
		}
		decoder := c.program("dwebp", stage, platform.FileArg(stage))
		ended, problem := wrap.Exec(ctx, call, decoder)
		if problem != nil {
			return &WrapError{Outcome: *problem}
		}
		if err := decoded(ended, width, height); err != nil {
			return err
		}
		if shouldVerifyLossless(flags) {
			return c.verifyLosslessPNG(ctx, call, r.Input, stage)
		}
		return nil
	}, func(reader io.Reader) error {
		if r.Dump {
			return checkPGM(reader, width, height, alpha)
		}
		return checkWebP(reader)
	})
	if err != nil {
		return Result{}, mapOutput(r.Output, err)
	}
	return res, nil
}
