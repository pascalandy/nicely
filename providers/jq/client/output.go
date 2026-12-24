package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// WriteResult reports a written file, or the plan of a dry run.
type WriteResult struct {
	Bytes int64
	// Count is the number of values. It stays 0 for raw text, whose strings can hold line breaks.
	Count     int64
	Overwrite bool
}

// Write runs a filter and publishes its output as one new or replaced file.
// A dry run executes the same filter without a file, so it refuses what the run refuses.
func (c Client) Write(ctx context.Context, call provider.Call, req Request) (WriteResult, error) {
	args, vars, err := c.prepare(ctx, call, req)
	if err != nil {
		return WriteResult{}, err
	}
	for _, path := range req.files(vars) {
		if platform.CheckDistinctPaths(path, req.Output) != nil {
			return WriteResult{}, &UsageError{Hint: "output", Detail: req.Output}
		}
	}
	out := platform.FileOutput{Path: req.Output, Replace: req.Force}
	if err := out.Check(); err != nil {
		return WriteResult{}, outputError(req.Output, err, &UsageError{Hint: "output", Detail: req.Output})
	}
	_, statErr := os.Lstat(req.Output)
	res := WriteResult{Overwrite: statErr == nil}
	program := c.program(firstInput(req), args)
	if req.DryRun {
		counter := &byteCounter{}
		program.Stdout = counter
		end, err := c.exec(ctx, call, program)
		if err == nil {
			err = ended(req, vars, end)
		}
		if err == nil && counter.n == 0 {
			err = &EmptyOutputError{}
		}
		return res, err
	}
	res.Bytes, err = out.Publish(func(stage string) error {
		end, problem, err := wrap.StreamFile(ctx, call, program, stage)
		if problem != nil {
			return &WrapOutcomeError{Outcome: *problem}
		}
		if err != nil {
			return &RuntimeError{Err: err}
		}
		if err := ended(req, vars, end); err != nil {
			return err
		}
		info, err := os.Stat(stage)
		if err != nil {
			return &RuntimeError{Err: err}
		}
		if info.Size() == 0 {
			return &EmptyOutputError{}
		}
		return nil
	}, func(r io.Reader) error {
		var err error
		if res.Count, err = verify(req, r); err != nil {
			return &RuntimeError{Err: err}
		}
		return nil
	})
	if err != nil {
		if isClientError(err) {
			return WriteResult{}, err
		}
		return WriteResult{}, outputError(req.Output, err, &RuntimeError{Err: err})
	}
	return res, nil
}

// verify reads the whole output in the format of its mode, and counts its values.
func verify(req Request, r io.Reader) (int64, error) {
	switch req.Mode {
	case Seq:
		return readRecords(r)
	case Text:
		end := byte('\n')
		if req.NUL {
			end = 0
		}
		tail := &tailReader{r: r}
		if _, err := io.Copy(io.Discard, tail); err != nil {
			return 0, err
		}
		if tail.last != end {
			return 0, fmt.Errorf("jq text ends with byte %d", tail.last)
		}
		return 0, nil
	default:
		return readValues(r, nil)
	}
}

func outputError(path string, err, fallback error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return fallback
	}
}

type byteCounter struct{ n int64 }

func (b *byteCounter) Write(p []byte) (int, error) {
	b.n += int64(len(p))
	return len(p), nil
}
