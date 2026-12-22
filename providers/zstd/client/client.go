package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs Zstandard CLI operations through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// TestResult reports archive integrity verification.
type TestResult struct {
	Input string
	Valid bool
}

// ListResult reports exact frame metadata parsed from LC_ALL=C zstd -l -v.
type ListResult struct {
	Input                 string
	Frames                int64
	CompressedBytes       int64
	UncompressedBytes     int64
	UncompressedSizeKnown bool
}

// BenchmarkResult reports a quiet zstd benchmark run.
type BenchmarkResult struct {
	Input  string
	Level  int
	Report string
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name:     "zstd",
		Args:     args,
		Env:      map[string]string{"LC_ALL": "C"},
		Stdout:   stdout,
		Manifest: c.Manifest,
		Input:    input,
	}
}

func (c Client) checkPrereq(ctx context.Context, call provider.Call) error {
	_, problem := wrap.Check(ctx, call, c.program("", nil, nil))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) execProgram(ctx context.Context, call provider.Call, input string, args []string, stdout io.Writer) (wrap.Ended, error) {
	var ended wrap.Ended
	var ran bool
	outcome := wrap.Run(ctx, call, c.program(input, args, stdout), func(e wrap.Ended) contract.Outcome {
		ended, ran = e, true
		return contract.Outcome{}
	})
	if !ran {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: outcome}
	}
	return ended, nil
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return &FileNotFoundError{Path: path}
		case errors.Is(err, fs.ErrPermission):
			return &PermissionDeniedError{Path: path}
		default:
			return &UsageError{HintKey: "input", Detail: err.Error()}
		}
	}
	return nil
}

func checkWriteTarget(input, output string, force bool) (platform.FileOutput, bool, error) {
	if err := checkInput(input); err != nil {
		return platform.FileOutput{}, false, err
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", Detail: err.Error()}
	}
	out := platform.FileOutput{Path: output, Replace: force}
	if err := out.Check(); err != nil {
		return platform.FileOutput{}, false, mapCheckOutputError(output, err)
	}
	_, statErr := os.Lstat(output)
	overwrite := statErr == nil && force
	return out, overwrite, nil
}

func mapCheckOutputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return &UsageError{HintKey: "output", Detail: err.Error()}
	}
}

func mapPublishError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	default:
		return &RuntimeError{Err: err}
	}
}

func (c Client) runStream(ctx context.Context, call provider.Call, input string, args []string, stagePath string, archiveErrors bool) error {
	f, err := os.OpenFile(stagePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	res, err := c.execProgram(ctx, call, input, args, f)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if res.Exit != 0 {
		if archiveErrors {
			return mapArchiveOutput(input, res.Stderr, res.Stdout)
		}
		return mapGenericStderr(input, res.Stderr)
	}
	if closeErr != nil {
		return &RuntimeError{Err: closeErr}
	}
	return nil
}

// Test verifies the integrity of one local Zstandard archive without writing files.
func (c Client) Test(ctx context.Context, call provider.Call, input string) (TestResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return TestResult{}, err
	}
	if err := checkInput(input); err != nil {
		return TestResult{}, err
	}
	res, err := c.execProgram(ctx, call, input, []string{"-q", "--test", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return TestResult{}, err
	}
	if res.Exit != 0 {
		return TestResult{}, mapArchiveOutput(input, res.Stderr, res.Stdout)
	}
	return TestResult{Input: input, Valid: true}, nil
}

func (c Client) testArchiveBytes(ctx context.Context, call provider.Call, input string) (int64, error) {
	res, err := c.execProgram(ctx, call, input, []string{"-v", "--test", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return 0, err
	}
	if res.Exit != 0 {
		return 0, mapArchiveOutput(input, res.Stderr, res.Stdout)
	}
	return ParseTestByteCount(input, res.Stderr)
}

// List inspects exact frame metadata of one local Zstandard archive via LC_ALL=C zstd -l -v.
func (c Client) List(ctx context.Context, call provider.Call, input string) (ListResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return ListResult{}, err
	}
	if err := checkInput(input); err != nil {
		return ListResult{}, err
	}
	res, err := c.execProgram(ctx, call, input, []string{"-l", "-v", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return ListResult{}, err
	}
	if res.Exit != 0 {
		return ListResult{}, mapArchiveOutput(input, res.Stderr, res.Stdout)
	}
	return ParseVerboseListing(input, res.Stdout)
}

// Benchmark runs a bounded quiet 1-second compression benchmark on one local file.
func (c Client) Benchmark(ctx context.Context, call provider.Call, input string, level int) (BenchmarkResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return BenchmarkResult{}, err
	}
	if level < 1 || level > 19 {
		return BenchmarkResult{}, &UsageError{HintKey: "level", Detail: "level out of range"}
	}
	if err := checkInput(input); err != nil {
		return BenchmarkResult{}, err
	}
	args := []string{"-q", fmt.Sprintf("-b%d", level), "-i1", "--", platform.FileArg(input)}
	res, err := c.execProgram(ctx, call, input, args, nil)
	if err != nil {
		return BenchmarkResult{}, err
	}
	if res.Exit != 0 {
		return BenchmarkResult{}, mapGenericStderr(input, res.Stderr)
	}
	report := strings.TrimSpace(strings.ReplaceAll(string(res.Stdout), "\r", ""))
	if report == "" {
		return BenchmarkResult{}, &RuntimeError{Err: fmt.Errorf("empty zstd benchmark report")}
	}
	return BenchmarkResult{Input: input, Level: level, Report: report}, nil
}
