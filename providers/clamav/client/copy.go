package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// CopyRequest describes one copy of an infected file, or its dry run.
type CopyRequest struct {
	Options
	Input, Output string
	Force, DryRun bool
}

// CopyResult reports a written or planned copy.
type CopyResult struct {
	Report
	Bytes     int64
	Overwrite bool
}

// Copy scans a file, and saves a copy of it only when it is infected. The dry run scans too.
func (c Client) Copy(ctx context.Context, call provider.Call, req CopyRequest) (CopyResult, error) {
	args, err := c.prepare(ctx, call, req.Options)
	if err != nil {
		return CopyResult{}, err
	}
	if err := checkFile("input", req.Input); err != nil {
		return CopyResult{}, err
	}
	if err := platform.CheckDistinctPaths(req.Input, req.Output); err != nil {
		return CopyResult{}, &UsageError{Field: "output", Detail: err.Error()}
	}
	out := platform.FileOutput{Path: req.Output, Replace: req.Force}
	if err := out.Check(); err != nil {
		return CopyResult{}, outputError(req.Output, err, &UsageError{Field: "output", Detail: err.Error()})
	}
	work, remove, err := workspace()
	if err != nil {
		return CopyResult{}, err
	}
	defer remove()
	_, statErr := os.Lstat(req.Output)
	result := CopyResult{Overwrite: statErr == nil}
	folder := filepath.Join(work, "copy")
	if !req.DryRun {
		args = append(args, "--copy="+folder)
	}
	scan := func() error {
		if result.Report, err = c.single(ctx, call, req.Options, work, req.Input, args); err != nil {
			return err
		}
		if len(result.Files[0].Matches) == 0 {
			return &PathError{Code: CodeNotInfected, Path: req.Input}
		}
		return nil
	}
	if req.DryRun {
		if err := scan(); err != nil {
			return CopyResult{}, err
		}
		info, err := os.Stat(req.Input)
		if err != nil {
			return CopyResult{}, inputError("input", req.Input, err)
		}
		result.Bytes = info.Size()
		return result, nil
	}
	// The scan runs inside Publish, which sees a file that another program puts there meanwhile.
	var scanErr error
	size, err := out.Publish(
		func(stage string) error {
			if scanErr = scan(); scanErr != nil {
				return scanErr
			}
			return take(folder, stage)
		},
		func(r io.Reader) error { return sameContent(r, req.Input) },
	)
	switch {
	case scanErr != nil:
		return CopyResult{}, scanErr
	case err != nil:
		return CopyResult{}, outputError(req.Output, err, &RuntimeError{Err: err})
	}
	result.Bytes = size
	return result, nil
}

// take moves the one file that clamscan copied to the stage of the output.
func take(folder, stage string) error {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	if len(entries) != 1 {
		return fmt.Errorf("clamscan made %d copies", len(entries))
	}
	source, err := os.Open(filepath.Join(folder, entries[0].Name()))
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

func sameContent(r io.Reader, input string) error {
	source, err := os.Open(input)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	want, got := sha256.New(), sha256.New()
	if _, err := io.Copy(want, source); err != nil {
		return err
	}
	if _, err := io.Copy(got, r); err != nil {
		return err
	}
	if !bytes.Equal(want.Sum(nil), got.Sum(nil)) {
		return fmt.Errorf("the copy differs from the file")
	}
	return nil
}

func outputError(path string, err, other error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &PathError{Code: CodeOutputConflict, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{Code: CodePermissionDenied, Path: path}
	default:
		return other
	}
}
