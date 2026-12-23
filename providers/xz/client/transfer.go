package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

var xzMagic = []byte{0xfd, 0x37, 0x7a, 0x58, 0x5a, 0x00}

// CompressRequest describes one xz compress call or dry run.
type CompressRequest struct {
	Input   string
	Output  string
	Level   int
	Extreme bool
	Force   bool
	DryRun  bool
}

// CompressResult reports a completed or planned compression.
type CompressResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Level        int
	Extreme      bool
	Overwrite    bool
	DryRun       bool
}

// DecompressRequest describes one xz decompress call or dry run.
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

func verifyMagicPrefix(r io.Reader) error {
	head := make([]byte, len(xzMagic))
	if _, err := io.ReadFull(r, head); err != nil {
		return &RuntimeError{Err: fmt.Errorf("short staged output: %w", err)}
	}
	if !bytes.Equal(head, xzMagic) {
		return &RuntimeError{Err: fmt.Errorf("unexpected xz magic header")}
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return &RuntimeError{Err: err}
	}
	return nil
}

type streamMatcher struct {
	src *os.File
	buf []byte
	err error
}

func (m *streamMatcher) Write(p []byte) (int, error) {
	if m.err != nil || len(p) == 0 {
		return len(p), nil
	}
	if cap(m.buf) < len(p) {
		m.buf = make([]byte, len(p))
	}
	chunk := m.buf[:len(p)]
	n, err := io.ReadFull(m.src, chunk)
	if err != nil {
		m.err = fmt.Errorf("decompressed output exceeds input length")
		return len(p), nil
	}
	if !bytes.Equal(chunk[:n], p) {
		m.err = fmt.Errorf("decompressed bytes differ from input")
	}
	return len(p), nil
}

func (m *streamMatcher) finish() error {
	if m.err != nil {
		return m.err
	}
	var tail [1]byte
	if n, err := m.src.Read(tail[:]); n != 0 || !errors.Is(err, io.EOF) {
		return fmt.Errorf("decompressed output truncated relative to input")
	}
	return nil
}

func (c Client) verifyRoundTrip(ctx context.Context, call provider.Call, inputPath, stagePath string) error {
	src, err := os.Open(inputPath)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	defer func() { _ = src.Close() }()
	matcher := &streamMatcher{src: src}
	res, err := c.execProgram(ctx, call, stagePath, []string{"-d", "-c", "--", platform.FileArg(stagePath)}, matcher)
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		return &RuntimeError{Err: fmt.Errorf("staged archive failed round-trip decompression")}
	}
	if err := matcher.finish(); err != nil {
		return &RuntimeError{Err: err}
	}
	return nil
}

// Compress validates inputs, checks destination rules, compresses via FileOutput, and verifies round-trip equality.
func (c Client) Compress(ctx context.Context, call provider.Call, req CompressRequest) (CompressResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return CompressResult{}, err
	}
	if req.Level < 0 || req.Level > 9 {
		return CompressResult{}, &UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "level out of range"}
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return CompressResult{}, err
	}
	result := CompressResult{
		Input: req.Input, Output: req.Output, Level: req.Level,
		Extreme: req.Extreme, Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	args := []string{"-z", "-c", fmt.Sprintf("-%d", req.Level)}
	if req.Extreme {
		args = append(args, "-e")
	}
	args = append(args, "--", platform.FileArg(req.Input))
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath, false); err != nil {
				return err
			}
			return c.verifyRoundTrip(ctx, call, req.Input, stagePath)
		},
		verifyMagicPrefix,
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

// Decompress validates inputs, verifies archive metadata and decoded byte count, and publishes via FileOutput.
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
	meta, err := c.listArchive(ctx, call, req.Input)
	if err != nil {
		return DecompressResult{}, err
	}
	if meta.UncompressedBytes == 0 {
		return DecompressResult{}, &EmptyOutputError{Path: req.Input}
	}
	args := []string{"-d", "-c", "--", platform.FileArg(req.Input)}
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath, true); err != nil {
				return err
			}
			info, statErr := os.Stat(stagePath)
			if statErr != nil {
				return &RuntimeError{Err: statErr}
			}
			if info.Size() != meta.UncompressedBytes {
				return &RuntimeError{Err: fmt.Errorf("decompressed size %d does not match archive index %d", info.Size(), meta.UncompressedBytes)}
			}
			return nil
		},
		func(r io.Reader) error {
			n, copyErr := io.Copy(io.Discard, r)
			if copyErr != nil || n != meta.UncompressedBytes {
				return &RuntimeError{Err: fmt.Errorf("verified output size %d does not match archive index %d", n, meta.UncompressedBytes)}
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
