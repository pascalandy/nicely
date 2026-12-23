package client

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// CompressRequest describes one gzip compress call or dry run.
type CompressRequest struct {
	Input     string
	Output    string
	Level     int
	NoName    bool
	Rsyncable bool
	Force     bool
	DryRun    bool
}

// CompressResult reports a completed or planned compression.
type CompressResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Level        int
	NoName       bool
	Rsyncable    bool
	Overwrite    bool
	DryRun       bool
}

// DecompressRequest describes one gzip decompress call or dry run.
type DecompressRequest struct {
	Input  string
	Output string
	Force  bool
	DryRun bool
}

// DecompressResult reports a completed or planned decompression.
type DecompressResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Overwrite    bool
	DryRun       bool
}

func isClientError(err error) bool {
	var wrapErr *WrapOutcomeError
	var notFound *FileNotFoundError
	var perm *PermissionDeniedError
	var invalid *InvalidArchiveError
	var empty *EmptyOutputError
	var usage *UsageError
	var runtimeErr *RuntimeError
	return errors.As(err, &wrapErr) || errors.As(err, &notFound) || errors.As(err, &perm) ||
		errors.As(err, &invalid) || errors.As(err, &empty) || errors.As(err, &usage) || errors.As(err, &runtimeErr)
}

// Compress validates inputs, checks destination rules, and compresses input into output via FileOutput.
func (c Client) Compress(ctx context.Context, call provider.Call, req CompressRequest) (CompressResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return CompressResult{}, err
	}
	if req.Level < 1 || req.Level > 9 {
		return CompressResult{}, &UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "level out of range"}
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return CompressResult{}, err
	}
	result := CompressResult{
		Input: req.Input, Output: req.Output, Level: req.Level,
		NoName: req.NoName, Rsyncable: req.Rsyncable, Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	args := []string{"-c", fmt.Sprintf("-%d", req.Level)}
	if req.NoName {
		args = append(args, "-n")
	}
	if req.Rsyncable {
		args = append(args, "--rsyncable")
	}
	args = append(args, "--", platform.FileArg(req.Input))

	written, err := out.Publish(
		func(stagePath string) error {
			return c.runStream(ctx, call, req.Input, args, stagePath)
		},
		func(r io.Reader) error {
			return verifyCompressedMatches(req.Input, r)
		},
	)
	if err != nil {
		if isClientError(err) {
			return CompressResult{}, err
		}
		return CompressResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

// Decompress validates inputs, checks destination rules, and extracts input into output via FileOutput.
func (c Client) Decompress(ctx context.Context, call provider.Call, req DecompressRequest) (DecompressResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return DecompressResult{}, err
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return DecompressResult{}, err
	}
	result := DecompressResult{Input: req.Input, Output: req.Output, Overwrite: overwrite, DryRun: req.DryRun}
	if req.DryRun {
		return result, nil
	}
	args := []string{"-d", "-c", "--", platform.FileArg(req.Input)}
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath); err != nil {
				return err
			}
			info, statErr := os.Stat(stagePath)
			if statErr != nil {
				return &RuntimeError{Err: statErr}
			}
			if info.Size() == 0 {
				return &EmptyOutputError{Path: req.Input}
			}
			return nil
		},
		func(r io.Reader) error {
			n, copyErr := io.Copy(io.Discard, r)
			if copyErr != nil || n == 0 {
				return &RuntimeError{Err: copyErr}
			}
			return nil
		},
	)
	if err != nil {
		if isClientError(err) {
			return DecompressResult{}, err
		}
		return DecompressResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}

func verifyCompressedMatches(inputPath string, gzReader io.Reader) error {
	gr, err := gzip.NewReader(gzReader)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	defer func() { _ = gr.Close() }()
	src, err := os.Open(inputPath)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	defer func() { _ = src.Close() }()
	if err := compareStreams(src, gr); err != nil {
		return &RuntimeError{Err: err}
	}
	if err := gr.Close(); err != nil {
		return &RuntimeError{Err: err}
	}
	var trailing [1]byte
	if n, err := gzReader.Read(trailing[:]); n != 0 || !errors.Is(err, io.EOF) {
		return &RuntimeError{Err: fmt.Errorf("unexpected trailing bytes")}
	}
	return nil
}

func compareStreams(a, b io.Reader) error {
	bufA, bufB := make([]byte, 32*1024), make([]byte, 32*1024)
	for {
		nA, errA := io.ReadFull(a, bufA)
		nB, errB := io.ReadFull(b, bufB)
		if nA != nB || !bytes.Equal(bufA[:nA], bufB[:nB]) {
			return fmt.Errorf("decompressed bytes differ from input")
		}
		eofA := errors.Is(errA, io.EOF) || errors.Is(errA, io.ErrUnexpectedEOF)
		eofB := errors.Is(errB, io.EOF) || errors.Is(errB, io.ErrUnexpectedEOF)
		if errA != nil && !eofA {
			return errA
		}
		if errB != nil && !eofB {
			return errB
		}
		if eofA && eofB {
			return nil
		}
		if eofA != eofB {
			return fmt.Errorf("decompressed stream length mismatch")
		}
	}
}
