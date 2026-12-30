// Package client runs GNU ddrescue on regular files, and checks and publishes what it writes.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// MaxOutputPosition bounds the empty space that an offset can put before the data.
const MaxOutputPosition = 1_000_000_000_000

// Client runs ddrescue for one call.
type Client struct {
	Manifest []byte
	Call     provider.Call
	// Input is the file that the answer to a signal names.
	Input string
}

// Area selects a part of the input, and its place in the image. Size 0 means up to the end of the input.
// A negative OutputPosition means the same position as in the input.
type Area struct{ Position, Size, OutputPosition int64 }

func (c Client) program(args []string) wrap.Program {
	return wrap.Program{Name: "ddrescue", Args: args, Env: map[string]string{"LC_ALL": "C"}, DiscardStdout: true, Manifest: c.Manifest, Input: c.Input}
}

// ready refuses a call without a usable ddrescue, and stops a call that got a signal.
func (c Client) ready(ctx context.Context) error {
	if _, problem := wrap.Check(ctx, c.Call, c.program(nil)); problem != nil {
		return &OutcomeError{*problem}
	}
	return nil
}

// run starts ddrescue. The files follow the options, and a name never reads as an option.
func (c Client) run(ctx context.Context, options []string, files ...string) error {
	args := append(slices.Clone(options), "--")
	for _, file := range files {
		args = append(args, platform.FileArg(file))
	}
	ended, problem := wrap.Exec(ctx, c.Call, c.program(args))
	if problem != nil {
		return &OutcomeError{*problem}
	}
	if ended.Exit != 0 {
		return failed(fmt.Errorf("ddrescue ended with exit %d: %.300s", ended.Exit, ended.Stderr))
	}
	if len(bytes.TrimSpace(ended.Stderr)) > 0 {
		return failed(fmt.Errorf("ddrescue wrote to stderr on exit 0: %.300s", ended.Stderr))
	}
	return nil
}

// stoppable ends a long read when the call gets a signal.
type stoppable struct {
	ctx context.Context
	c   Client
	r   io.Reader
}

func (s stoppable) Read(p []byte) (int, error) {
	if s.ctx.Err() != nil {
		if err := s.c.ready(s.ctx); err != nil {
			return 0, err
		}
		return 0, s.ctx.Err()
	}
	return s.r.Read(p)
}

// duplicate copies a file of the user to a private path.
func (c Client) duplicate(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, stoppable{ctx, c, in})
	return errors.Join(err, out.Close())
}

// checkInput accepts only a regular file that the user can read. So no device passes. It gives the size.
func checkInput(field, path string) (int64, error) {
	err := platform.CheckRegularInput(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, &Refusal{Code: CodeFileNotFound, Path: path, Err: err}
	case errors.Is(err, fs.ErrPermission):
		return 0, &Refusal{Code: CodePermissionDenied, Path: path, Err: err}
	case err != nil:
		return 0, usage(field, err.Error())
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, failed(err)
	}
	return info.Size(), nil
}

// checkDistinct refuses an output that is also another file of the call.
func checkDistinct(outputs []string, inputs ...string) error {
	for i, output := range outputs {
		for _, other := range append(slices.Clone(inputs), outputs[:i]...) {
			if err := platform.CheckDistinctPaths(output, other); err != nil {
				return usage("output", err.Error())
			}
		}
	}
	return nil
}

// within gives the part of the input that an area selects.
func (a Area) within(size int64) (Range, error) {
	switch {
	case size == 0:
		return Range{}, &Refusal{Code: CodeNothingToDo}
	case a.Position < 0 || a.Position >= size:
		return Range{}, usage("position", fmt.Sprintf("--position must be from 0 to %d for this input", size-1))
	case a.Size < 0:
		return Range{}, usage("size", "--size must be at least 1")
	case a.OutputPosition > MaxOutputPosition:
		return Range{}, usage("output_position", fmt.Sprintf("--output-position must be at most %d", MaxOutputPosition))
	case a.Size == 0 || a.Size > size-a.Position:
		return Range{a.Position, size}, nil
	}
	return Range{a.Position, a.Position + a.Size}, nil
}

// shift is the distance from a position in the input to its place in the image.
func (a Area) shift() int64 {
	if a.OutputPosition < 0 {
		return 0
	}
	return a.OutputPosition - a.Position
}

func (a Area) options() []string {
	var options []string
	if a.Position > 0 {
		options = append(options, fmt.Sprintf("--input-position=%d", a.Position))
	}
	if a.Size > 0 {
		options = append(options, fmt.Sprintf("--size=%d", a.Size))
	}
	if a.OutputPosition >= 0 {
		options = append(options, fmt.Sprintf("--output-position=%d", a.OutputPosition))
	}
	return options
}

// target is one output, with its state before the work.
type target struct {
	platform.FileOutput
	was fs.FileInfo
}

// newTarget checks an output. Allowed lists the paths that the user lets the call replace.
func newTarget(path string, allowed []string) (target, error) {
	was, err := os.Lstat(path)
	if err != nil {
		was = nil
	}
	t := target{platform.FileOutput{Path: path, Replace: slices.Contains(allowed, path)}, was}
	if err := t.Check(); err != nil {
		return t, outputError(path, err, usage("output", err.Error()))
	}
	return t, nil
}

// publish makes a file at a private path, checks it, and gives it its name.
func (c Client) publish(ctx context.Context, t target, produce func(string) error, verify func(io.Reader) error) (int64, error) {
	size, err := t.Publish(produce, func(r io.Reader) error {
		if err := verify(stoppable{ctx, c, r}); err != nil {
			return err
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		return t.unchanged()
	})
	if err != nil {
		return 0, outputError(t.Path, err, failed(err))
	}
	return size, nil
}

func (t target) unchanged() error {
	now, err := os.Lstat(t.Path)
	if t.was == nil {
		// Without Replace, Publish itself refuses a file that appeared.
		if err == nil && t.Replace {
			return platform.ErrOutputChanged
		}
		return nil
	}
	if err != nil || !platform.Unchanged(t.was, now) {
		return platform.ErrOutputChanged
	}
	return nil
}
