package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs XZ Utils operations through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// TestResult reports archive integrity verification.
type TestResult struct {
	Input string
	Valid bool
}

// ListResult reports exact metadata parsed from LC_ALL=C xz --robot --list.
type ListResult struct {
	Input             string
	Streams           int64
	Blocks            int64
	CompressedBytes   int64
	UncompressedBytes int64
	Check             string
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name: "xz",
		Args: args,
		Env: map[string]string{
			"LC_ALL":      "C",
			"XZ_OPT":      "",
			"XZ_DEFAULTS": "",
		},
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
	ended, problem := wrap.Exec(ctx, call, c.program(input, args, stdout))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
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
		case errors.Is(err, fs.ErrInvalid):
			return &UsageError{HintKey: "input", MsgKey: "input_not_regular", Detail: err.Error()}
		default:
			return &UsageError{HintKey: "input", Detail: err.Error(), Outside: err}
		}
	}
	return nil
}

func checkWriteTarget(input, output string, force bool) (platform.FileOutput, bool, error) {
	if err := checkInput(input); err != nil {
		return platform.FileOutput{}, false, err
	}
	if err := platform.CheckDistinctPaths(input, output); err != nil {
		return platform.FileOutput{}, false, &UsageError{HintKey: "output", MsgKey: "same_path", Detail: err.Error()}
	}
	out := platform.FileOutput{Path: output, Replace: force}
	if err := out.Check(); err != nil {
		return platform.FileOutput{}, false, mapCheckOutputError(output, err)
	}
	_, statErr := os.Lstat(output)
	return out, statErr == nil && force, nil
}

func mapCheckOutputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteRequiredError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &OutputConflictError{Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PermissionDeniedError{Path: path}
	case errors.Is(err, fs.ErrNotExist):
		return &UsageError{HintKey: "output", MsgKey: "output_parent_missing", Detail: err.Error()}
	case errors.Is(err, fs.ErrInvalid):
		return &UsageError{HintKey: "output", MsgKey: "output_invalid", Detail: err.Error()}
	default:
		return &UsageError{HintKey: "output", Detail: err.Error(), Outside: err}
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
	res, problem, err := wrap.StreamFile(ctx, call, c.program(input, args, nil), stagePath)
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if res.Exit != 0 {
		return mapStderr(input, res.Stderr, archiveErrors)
	}
	return nil
}

// Test verifies the integrity of one local XZ archive without writing files.
func (c Client) Test(ctx context.Context, call provider.Call, input string) (TestResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return TestResult{}, err
	}
	if err := checkInput(input); err != nil {
		return TestResult{}, err
	}
	res, err := c.execProgram(ctx, call, input, []string{"-t", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return TestResult{}, err
	}
	if res.Exit != 0 {
		return TestResult{}, mapStderr(input, res.Stderr, true)
	}
	return TestResult{Input: input, Valid: true}, nil
}

// List inspects stream, block, and exact byte metadata via LC_ALL=C xz --robot --list.
func (c Client) List(ctx context.Context, call provider.Call, input string) (ListResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return ListResult{}, err
	}
	if err := checkInput(input); err != nil {
		return ListResult{}, err
	}
	return c.listArchive(ctx, call, input)
}

func (c Client) listArchive(ctx context.Context, call provider.Call, input string) (ListResult, error) {
	res, err := c.execProgram(ctx, call, input, []string{"--robot", "--list", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return ListResult{}, err
	}
	if res.Exit != 0 {
		return ListResult{}, mapStderr(input, res.Stderr, true)
	}
	return ParseRobotList(input, res.Stdout)
}

func validRobotRatio(raw string) bool {
	if raw == "---" {
		return true
	}
	v, err := strconv.ParseFloat(raw, 64)
	return err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0
}

// ParseRobotList parses strict tab-separated LC_ALL=C xz --robot --list output for one file.
func ParseRobotList(input string, stdout []byte) (ListResult, error) {
	raw := strings.TrimSuffix(string(stdout), "\n")
	if raw == "" {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("empty xz --robot --list output")}
	}
	lines := strings.Split(raw, "\n")
	if len(lines) != 3 {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("unexpected xz --robot --list line count: %d", len(lines))}
	}
	nameRow := strings.Split(lines[0], "\t")
	fileRow := strings.Split(lines[1], "\t")
	totalsRow := strings.Split(lines[2], "\t")
	if len(nameRow) != 2 || nameRow[0] != "name" || nameRow[1] == "" {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("malformed name row in xz --robot --list")}
	}
	if len(fileRow) != 8 || fileRow[0] != "file" {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("malformed file row in xz --robot --list")}
	}
	if len(totalsRow) != 9 || totalsRow[0] != "totals" || !slices.Equal(totalsRow[1:8], fileRow[1:8]) || totalsRow[8] != "1" {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("malformed totals row in xz --robot --list")}
	}
	streams, e1 := strconv.ParseInt(fileRow[1], 10, 64)
	blocks, e2 := strconv.ParseInt(fileRow[2], 10, 64)
	comp, e3 := strconv.ParseInt(fileRow[3], 10, 64)
	uncomp, e4 := strconv.ParseInt(fileRow[4], 10, 64)
	padding, e5 := strconv.ParseInt(fileRow[7], 10, 64)
	check := strings.TrimSpace(fileRow[6])
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil ||
		streams < 1 || blocks < 0 || comp < 0 || uncomp < 0 || padding < 0 ||
		!validRobotRatio(fileRow[5]) || check == "" || check != fileRow[6] {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("invalid columns in xz --robot --list")}
	}
	return ListResult{
		Input: input, Streams: streams, Blocks: blocks,
		CompressedBytes: comp, UncompressedBytes: uncomp, Check: check,
	}, nil
}
