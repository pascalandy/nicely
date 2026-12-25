package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// ExtractRequest describes one extraction or its dry run.
type ExtractRequest struct {
	Request
	Output string
	Force  bool
	DryRun bool
}

// ExtractResult reports a written or planned payload.
type ExtractResult struct {
	Code         Code
	PayloadBytes int64
	Overwrite    bool
}

// Extract writes the exact payload bytes of the one code of an image to a new file.
func (c Client) Extract(ctx context.Context, call provider.Call, req ExtractRequest) (ExtractResult, error) {
	if err := c.prerequisite(ctx, call); err != nil {
		return ExtractResult{}, err
	}
	if err := req.check(); err != nil {
		return ExtractResult{}, err
	}
	if err := checkInput(req.Input); err != nil {
		return ExtractResult{}, err
	}
	if err := platform.CheckDistinctPaths(req.Input, req.Output); err != nil {
		return ExtractResult{}, &UsageError{Field: "output", Detail: err.Error()}
	}
	out := platform.FileOutput{Path: req.Output, Replace: req.Force}
	if err := out.Check(); err != nil {
		return ExtractResult{}, outputError(req.Output, err, &UsageError{Field: "output", Detail: err.Error()})
	}
	_, statErr := os.Lstat(req.Output)
	codes, err := c.read(ctx, call, req.Request, true)
	switch {
	case err != nil:
		return ExtractResult{}, err
	case len(codes) == 0:
		return ExtractResult{}, &PathError{Code: CodeNoCode, Path: req.Input}
	case len(codes) > 1:
		return ExtractResult{}, &MultipleCodesError{Path: req.Input, Count: len(codes)}
	}
	payload := codes[0].Payload
	result := ExtractResult{Code: codes[0], PayloadBytes: int64(len(payload)), Overwrite: statErr == nil}
	if req.DryRun {
		return result, nil
	}
	_, err = out.Publish(
		func(stage string) error { return os.WriteFile(stage, payload, 0o600) },
		func(r io.Reader) error {
			written, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if !bytes.Equal(written, payload) {
				return fmt.Errorf("the staged file differs from the payload")
			}
			return nil
		},
	)
	if err != nil {
		return ExtractResult{}, outputError(req.Output, err, &RuntimeError{Err: err})
	}
	return result, nil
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
