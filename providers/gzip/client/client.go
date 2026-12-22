package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs GNU gzip operations through sdk/wrap and sdk/platform.
type Client struct {
	Manifest []byte
}

// TestResult reports archive integrity verification.
type TestResult struct {
	Input string
	Valid bool
}

// ListResult reports typed metadata parsed from LC_ALL=C gzip -l.
type ListResult struct {
	Input             string
	CompressedBytes   int64
	UncompressedBytes int64
	RatioPercent      float64
	UncompressedName  string
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name:     "gzip",
		Args:     args,
		Env:      map[string]string{"LC_ALL": "C"},
		Stdout:   stdout,
		Manifest: c.Manifest,
		Input:    input,
	}
}

func (c Client) checkPrereq(ctx context.Context, call provider.Call) error {
	found, problem := wrap.Check(ctx, call, c.program("", nil, nil))
	if problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return checkGNUVariant(ctx, call, found.Path)
}

func checkGNUVariant(ctx context.Context, call provider.Call, binPath string) error {
	var stdout, stderr runner.Capture
	stdout.Limit, stderr.Limit = 4096, 4096
	env := runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"})
	res, err := runner.Run(ctx, runner.Program{
		Path:             binPath,
		Args:             []string{"--version"},
		Env:              env,
		Stdout:           &stdout,
		Stderr:           &stderr,
		Limit:            wrap.ProbeLimit,
		KeepParentReaper: true,
	})
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if res.Signal != nil {
		code := contract.Terminated
		if res.Signal.String() == "interrupt" {
			code = contract.Interrupted
		}
		return &WrapOutcomeError{Outcome: contract.Outcome{
			Errors: []contract.Problem{{Code: code, Message: "Interrupted while checking gzip."}},
		}}
	}
	probe := strings.ToLower(string(stdout.Bytes()) + "\n" + string(stderr.Bytes()))
	if strings.Contains(probe, "apple gzip") {
		msg := "Apple gzip is not supported because it lacks GNU gzip options such as --rsyncable."
		hint := "brew install gzip"
		if call.Printer != nil {
			msg = call.Printer.T("gzip.error.apple_gzip")
			hint = call.Printer.T("gzip.hint.apple_gzip")
		}
		return &WrapOutcomeError{Outcome: contract.Outcome{
			Errors: []contract.Problem{{
				Code:    contract.PrereqMissing,
				Message: msg,
				Hint:    hint,
				Next:    []string{"brew", "install", "gzip"},
			}},
		}}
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

func (c Client) runStream(ctx context.Context, call provider.Call, input string, args []string, stagePath string) error {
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
		return mapStderr(input, res.Stderr)
	}
	if closeErr != nil {
		return &RuntimeError{Err: closeErr}
	}
	return nil
}

// Test verifies the integrity of one local gzip archive without writing files.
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
		return TestResult{}, mapStderr(input, res.Stderr)
	}
	return TestResult{Input: input, Valid: true}, nil
}

// List inspects compressed and uncompressed sizes of one gzip archive via LC_ALL=C gzip -l.
func (c Client) List(ctx context.Context, call provider.Call, input string) (ListResult, error) {
	if err := c.checkPrereq(ctx, call); err != nil {
		return ListResult{}, err
	}
	if err := checkInput(input); err != nil {
		return ListResult{}, err
	}
	res, err := c.execProgram(ctx, call, input, []string{"-l", "--", platform.FileArg(input)}, nil)
	if err != nil {
		return ListResult{}, err
	}
	if res.Exit != 0 {
		return ListResult{}, mapStderr(input, res.Stderr)
	}
	return parseListOutput(input, res.Stdout)
}

func parseListOutput(input string, stdout []byte) (ListResult, error) {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(stdout)), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) < 2 {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("unexpected gzip -l output")}
	}
	fields := strings.Fields(lines[1])
	if len(fields) < 4 {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("malformed gzip -l row")}
	}
	comp, err1 := strconv.ParseInt(fields[0], 10, 64)
	uncomp, err2 := strconv.ParseInt(fields[1], 10, 64)
	ratioStr, hasPct := strings.CutSuffix(fields[2], "%")
	ratio, err3 := strconv.ParseFloat(ratioStr, 64)
	if err1 != nil || err2 != nil || !hasPct || err3 != nil || comp < 0 || uncomp < 0 {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("invalid numeric columns in gzip -l")}
	}
	if uncomp == 0 {
		ratio = 0
	} else if math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return ListResult{}, &RuntimeError{Err: fmt.Errorf("non-finite ratio in gzip -l")}
	}
	return ListResult{
		Input:             input,
		CompressedBytes:   comp,
		UncompressedBytes: uncomp,
		RatioPercent:      ratio,
		UncompressedName:  deriveUncompressedName(input),
	}, nil
}

func deriveUncompressedName(input string) string {
	base := filepath.Base(input)
	lower := strings.ToLower(base)
	for _, ext := range []string{".tgz", ".taz"} {
		if strings.HasSuffix(lower, ext) && len(base) > len(ext) {
			return base[:len(base)-len(ext)] + ".tar"
		}
	}
	for _, ext := range []string{".gz", "-gz", ".z", "-z", "_z"} {
		if strings.HasSuffix(lower, ext) && len(base) > len(ext) {
			return base[:len(base)-len(ext)]
		}
	}
	return base
}
