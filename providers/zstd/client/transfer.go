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

const (
	DefaultMaxDict = 112640
	MinMaxDict     = 256
	MaxMaxDict     = 104857600
)

var (
	zstdFrameMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}
	zstdDictMagic  = []byte{0x37, 0xa4, 0x30, 0xec}
)

// CompressRequest describes one zstd compress call or dry run.
type CompressRequest struct {
	Input  string
	Output string
	Level  int
	Force  bool
	DryRun bool
}

// CompressResult reports a completed or planned compression.
type CompressResult struct {
	Input        string
	Output       string
	BytesWritten int64
	Level        int
	Overwrite    bool
	DryRun       bool
}

// DecompressRequest describes one zstd decompress call or dry run.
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

// TrainRequest describes one zstd dictionary training call or dry run.
type TrainRequest struct {
	Output  string
	Inputs  []string
	MaxDict int
	Force   bool
	DryRun  bool
}

// TrainResult reports a completed or planned dictionary build.
type TrainResult struct {
	Output       string
	BytesWritten int64
	SampleCount  int
	MaxDict      int
	Overwrite    bool
	DryRun       bool
}

func isClientError(err error) bool {
	var wrapErr *WrapOutcomeError
	var notFound *FileNotFoundError
	var perm *PermissionDeniedError
	var invalid *InvalidArchiveError
	var empty *EmptyOutputError
	var trainErr *InvalidTrainingError
	var usage *UsageError
	var runtimeErr *RuntimeError
	return errors.As(err, &wrapErr) || errors.As(err, &notFound) || errors.As(err, &perm) ||
		errors.As(err, &invalid) || errors.As(err, &empty) || errors.As(err, &trainErr) ||
		errors.As(err, &usage) || errors.As(err, &runtimeErr)
}

func verifyMagicPrefix(r io.Reader, magic []byte) error {
	head := make([]byte, len(magic))
	if _, err := io.ReadFull(r, head); err != nil {
		return &RuntimeError{Err: fmt.Errorf("short staged output: %w", err)}
	}
	if !bytes.Equal(head, magic) {
		return &RuntimeError{Err: fmt.Errorf("unexpected zstd magic header")}
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return &RuntimeError{Err: err}
	}
	return nil
}

// streamMatcher compares streamed decompressed bytes against src without ever
// returning a write error that could block a child process on stdout.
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
	res, err := c.execProgram(ctx, call, stagePath, []string{"-q", "-d", "-c", "--", platform.FileArg(stagePath)}, matcher)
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
	if req.Level < 1 || req.Level > 19 {
		return CompressResult{}, &UsageError{HintKey: "level", MsgKey: "invalid_level", Detail: "level out of range"}
	}
	out, overwrite, err := checkWriteTarget(req.Input, req.Output, req.Force)
	if err != nil {
		return CompressResult{}, err
	}
	result := CompressResult{
		Input: req.Input, Output: req.Output, Level: req.Level,
		Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	args := []string{"-q", "-c", fmt.Sprintf("-%d", req.Level), "--", platform.FileArg(req.Input)}
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath, false); err != nil {
				return err
			}
			return c.verifyRoundTrip(ctx, call, req.Input, stagePath)
		},
		func(r io.Reader) error {
			return verifyMagicPrefix(r, zstdFrameMagic)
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

// Decompress validates inputs, verifies archive integrity and expected decoded byte count, and publishes via FileOutput.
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
	expectedBytes, err := c.testArchiveBytes(ctx, call, req.Input)
	if err != nil {
		return DecompressResult{}, err
	}
	if expectedBytes == 0 {
		return DecompressResult{}, &EmptyOutputError{Path: req.Input}
	}
	args := []string{"-q", "-d", "-c", "--", platform.FileArg(req.Input)}
	written, err := out.Publish(
		func(stagePath string) error {
			if err := c.runStream(ctx, call, req.Input, args, stagePath, true); err != nil {
				return err
			}
			info, statErr := os.Stat(stagePath)
			if statErr != nil {
				return &RuntimeError{Err: statErr}
			}
			if info.Size() != expectedBytes {
				return &RuntimeError{Err: fmt.Errorf("decompressed size %d does not match verified archive size %d", info.Size(), expectedBytes)}
			}
			return nil
		},
		func(r io.Reader) error {
			n, copyErr := io.Copy(io.Discard, r)
			if copyErr != nil || n != expectedBytes {
				return &RuntimeError{Err: fmt.Errorf("verified output size %d does not match archive size %d", n, expectedBytes)}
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

// Train validates sample files and destination rules, then builds a Zstandard dictionary via FileOutput.
func (c Client) Train(ctx context.Context, call provider.Call, req TrainRequest) (TrainResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return TrainResult{}, err
	}
	if len(req.Inputs) == 0 {
		return TrainResult{}, &UsageError{HintKey: "input", MsgKey: "no_samples", Detail: "at least one training sample is required"}
	}
	maxDict := req.MaxDict
	if maxDict == 0 {
		maxDict = DefaultMaxDict
	}
	if maxDict < MinMaxDict || maxDict > MaxMaxDict {
		return TrainResult{}, &UsageError{HintKey: "maxdict", MsgKey: "invalid_maxdict", Detail: "maxdict out of range"}
	}
	for _, sample := range req.Inputs {
		if err := checkInput(sample); err != nil {
			return TrainResult{}, err
		}
		if err := platform.CheckDistinctPaths(sample, req.Output); err != nil {
			return TrainResult{}, &UsageError{HintKey: "output", MsgKey: "same_path", Detail: err.Error()}
		}
	}
	out := platform.FileOutput{Path: req.Output, Replace: req.Force}
	if err := out.Check(); err != nil {
		return TrainResult{}, mapCheckOutputError(req.Output, err)
	}
	_, statErr := os.Lstat(req.Output)
	overwrite := statErr == nil && req.Force
	result := TrainResult{
		Output: req.Output, SampleCount: len(req.Inputs), MaxDict: maxDict,
		Overwrite: overwrite, DryRun: req.DryRun,
	}
	if req.DryRun {
		return result, nil
	}
	written, err := out.Publish(
		func(stagePath string) error {
			args := []string{"-q", "-f", "--train", fmt.Sprintf("--maxdict=%d", maxDict), "-o", stagePath, "--"}
			for _, sample := range req.Inputs {
				args = append(args, platform.FileArg(sample))
			}
			res, err := c.execProgram(ctx, call, req.Output, args, nil)
			if err != nil {
				return err
			}
			if res.Exit != 0 {
				return mapTrainOutput(req.Output, res.Stderr, res.Stdout)
			}
			return nil
		},
		func(r io.Reader) error {
			return verifyMagicPrefix(r, zstdDictMagic)
		},
	)
	if err != nil {
		if isClientError(err) {
			return TrainResult{}, err
		}
		return TrainResult{}, mapPublishError(req.Output, err)
	}
	result.BytesWritten = written
	return result, nil
}
