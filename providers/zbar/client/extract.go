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
	checkDestination := platform.WatchOutput(req.Output)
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
	var result ExtractResult
	extract := func() error {
		code, err := c.single(ctx, call, req.Request)
		result = ExtractResult{Code: code, PayloadBytes: int64(len(code.Payload)), Overwrite: statErr == nil}
		return err
	}
	if req.DryRun {
		err := extract()
		return result, err
	}
	// The read runs inside Publish, which sees a file that another program puts there meanwhile.
	var readErr error
	if err := checkDestination(); req.Force && err != nil {
		return ExtractResult{}, outputError(req.Output, err, err)
	}
	_, err := out.Publish(
		func(stage string) error {
			if readErr = extract(); readErr != nil {
				return readErr
			}
			return os.WriteFile(stage, result.Code.Payload, 0o600)
		},
		func(r io.Reader) error {
			written, err := io.ReadAll(r)
			if err != nil {
				return err
			}
			if !bytes.Equal(written, result.Code.Payload) {
				return fmt.Errorf("the staged file differs from the payload")
			}
			return nil
		},
	)
	switch {
	case readErr != nil:
		return ExtractResult{}, readErr
	case err != nil:
		return ExtractResult{}, outputError(req.Output, err, &RuntimeError{Err: err})
	}
	return result, nil
}

// single reads the exact payload of the one code of an image.
func (c Client) single(ctx context.Context, call provider.Call, req Request) (Code, error) {
	codes, err := c.read(ctx, call, req, true)
	switch {
	case err != nil:
		return Code{}, err
	case len(codes) == 0:
		return Code{}, &PathError{Code: CodeNoCode, Path: req.Input}
	case len(codes) > 1:
		return Code{}, &MultipleCodesError{Path: req.Input, Count: len(codes)}
	}
	return codes[0], nil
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
