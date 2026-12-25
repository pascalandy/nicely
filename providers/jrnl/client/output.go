package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
)

// WriteRequest tells whether the call may replace data, and whether it stops before the write.
type WriteRequest struct{ Force, DryRun bool }

// destination is an output with the file that the caller allowed to replace, if any.
type destination struct {
	platform.FileOutput
	force bool
	was   fs.FileInfo
}

// target checks an output before the work. A file that another program makes later is not the one that the caller allowed.
func target(path string, force bool) (destination, error) {
	if err := (platform.FileOutput{Path: path, Replace: force}).Check(); err != nil {
		return destination{}, outputError(path, err)
	}
	was, err := os.Lstat(path)
	if err != nil {
		was = nil
	}
	return destination{platform.FileOutput{Path: path, Replace: was != nil}, force, was}, nil
}

// unchanged reports whether the file to replace is still the one that target saw.
func (d destination) unchanged() bool {
	if d.was == nil {
		return true
	}
	now, err := os.Lstat(d.Path)
	return err == nil && os.SameFile(d.was, now) && d.was.Mode() == now.Mode() && d.was.Size() == now.Size() && d.was.ModTime().Equal(now.ModTime())
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &SubjectError{Code: CodeOutputConflict, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	default:
		return &UsageError{Field: "output", Detail: err.Error()}
	}
}

// publish writes content that the client checked already.
func (d destination) publish(content []byte) (int64, error) {
	size, err := d.Publish(
		func(stage string) error { return os.WriteFile(stage, content, 0o600) },
		func(r io.Reader) error {
			got, err := io.ReadAll(r)
			if err == nil && !bytes.Equal(got, content) {
				err = errors.New("the staged file differs from the result")
			}
			// This is the last step before the replacement, so another program has the least time to write between them.
			if err == nil && !d.unchanged() {
				err = platform.ErrOutputChanged
			}
			return err
		},
	)
	if err == nil {
		return size, nil
	}
	if d.force && errors.Is(err, fs.ErrExist) {
		err = platform.ErrOutputChanged
	}
	for _, known := range []error{fs.ErrExist, fs.ErrPermission, platform.ErrOutputChanged} {
		if errors.Is(err, known) {
			return 0, outputError(d.Path, err)
		}
	}
	return 0, &RuntimeError{Err: err}
}

func distinct(output string, inputs ...string) error {
	for _, input := range inputs {
		if err := platform.CheckDistinctPaths(input, output); err != nil {
			return &UsageError{Field: "output", Detail: err.Error()}
		}
	}
	return nil
}
