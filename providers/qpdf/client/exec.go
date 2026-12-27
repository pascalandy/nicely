// Package client runs qpdf and maps its output to typed results.
package client

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	runTimeout      = 90 * time.Second
	largeOutputSize = 64_000_000
)

type outputMode uint8

const (
	discardOutput outputMode = iota
	smallOutput
	largeOutput
)

type Client struct {
	call     *provider.Call
	manifest []byte
}

func New(call provider.Call, manifest []byte) *Client {
	return &Client{call: &call, manifest: manifest}
}

func NewDirect() *Client {
	return &Client{}
}

type exitRules struct {
	mode         exitMode
	jsonInputArg string
}

func (c *Client) invoke(ctx context.Context, opts CommonOpts, input string, rules exitRules, output outputMode, operands ...string) (rawResult, []string, error) {
	if input != "" {
		if err := ValidateInputFile(input, "input"); err != nil {
			return rawResult{}, nil, err
		}
	}
	if opts.PasswordFile != "" {
		if err := ValidateInputFile(opts.PasswordFile, "password-file"); err != nil {
			return rawResult{}, nil, err
		}
	}
	args, err := BuildCommonArgs(opts)
	if err != nil {
		return rawResult{}, nil, err
	}
	args = append(args, operands...)
	inline, sensitive, err := passwordArguments(args)
	if err != nil {
		return rawResult{}, nil, err
	}
	if inline {
		path, err := writeArgumentFile(args)
		if err != nil {
			return rawResult{}, nil, err
		}
		defer func() { _ = os.Remove(path) }()
		args = []string{"@" + path}
	}
	p := wrap.Program{
		Name: "qpdf", Args: args, Env: map[string]string{"LC_ALL": "C"},
		Input: input, Timeout: runTimeout, OutputLimit: wrap.OutputLimit, DiscardStdout: output == discardOutput,
	}
	if output == largeOutput {
		p.OutputLimit = largeOutputSize
	}
	var raw rawResult
	if c.call == nil {
		raw, err = runDirect(ctx, p)
	} else {
		decoded := false
		outcome := wrap.Run(ctx, *c.call, p, func(ended wrap.Ended) contract.Outcome {
			decoded = true
			raw = rawResult{exit: ended.Exit, stdout: ended.Stdout, stderr: ended.Stderr}
			return contract.Outcome{}
		})
		if !decoded {
			err = &WrapOutcomeError{Outcome: outcome}
		}
	}
	if err != nil {
		return rawResult{}, nil, err
	}
	raw.passwordArgs = sensitive
	raw.jsonInputArg = rules.jsonInputArg
	if rules.jsonInputArg != "" {
		raw.pdfInputArg = fileArg(input)
	}
	warnings, err := mapExit(rules.mode, raw)
	if opts.WarningExit0 {
		warnings = nil
	}
	return raw, warnings, err
}

func runDirect(ctx context.Context, p wrap.Program) (rawResult, error) {
	path, err := exec.LookPath(p.Name)
	if err != nil {
		outcome := contract.Outcome{Errors: []contract.Problem{{Code: contract.PrereqMissing}}}
		return rawResult{}, &WrapOutcomeError{Outcome: outcome}
	}
	stdout := runner.Capture{Limit: p.OutputLimit}
	stderr := runner.Capture{Limit: p.OutputLimit}
	var out io.Writer = &stdout
	if p.DiscardStdout {
		out = io.Discard
	}
	result, err := runner.Run(ctx, runner.Program{
		Path: path, Args: p.Args, Env: runner.Environ(os.Environ(), p.Env),
		Stdout: out, Stderr: &stderr, Limit: p.Timeout,
	})
	switch {
	case err != nil:
		return rawResult{}, &RuntimeError{Reason: "could not start qpdf"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "qpdf timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "qpdf stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}

type SimpleWriteReq struct {
	Input  string
	Output string
	Common CommonOpts
}

type WriteResult struct {
	Output       string
	Pass1Output  string
	BackupOutput string
	Warnings     []string
	Progress     []string
}

func (c *Client) write(ctx context.Context, req SimpleWriteReq, flags ...string) (WriteResult, error) {
	return c.writePDF(ctx, req, writeOptions{}, flags)
}

type writeOptions struct {
	pass1          *stagedOutput
	empty, replace bool
	jsonInputArg   string
	scrubJSON      bool
}

func (c *Client) writePDF(ctx context.Context, req SimpleWriteReq, opts writeOptions, flags []string) (WriteResult, error) {
	if opts.empty && (req.Input != "" || opts.replace) {
		return WriteResult{}, &UsageError{Name: "empty", Reason: "empty input cannot be combined with an input file or replace-input"}
	}
	if opts.replace && req.Output != "" {
		return WriteResult{}, &UsageError{Name: "output", Reason: "replace-input takes no output file"}
	}
	if !opts.empty && req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if !opts.replace && req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if opts.replace {
		return c.replaceInput(ctx, req, flags)
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return WriteResult{}, err
	}
	input := fileArg(req.Input)
	if opts.empty {
		input = "--empty"
	}
	args := append([]string{input}, flags...)
	return c.atomicWrite(ctx, req, opts, args)
}

func (c *Client) replaceInput(ctx context.Context, req SimpleWriteReq, flags []string) (WriteResult, error) {
	path, err := filepath.EvalSymlinks(req.Input)
	if err != nil {
		return WriteResult{}, inputFileError(req.Input, "input", err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return WriteResult{}, inputFileError(req.Input, "input", err)
	}
	backup := path + ".~qpdf-orig"
	beforeInfo, beforeErr := os.Lstat(backup)
	temp := path + ".~qpdf-temp#"
	if _, err := os.Lstat(temp); !os.IsNotExist(err) {
		return WriteResult{}, &RuntimeError{Reason: "qpdf replacement temp path is unavailable"}
	}
	args := append([]string{fileArg(path)}, flags...)
	result, err := c.runWrite(ctx, req, exitRules{}, req.Input, append(args, "--replace-input"))
	if err != nil {
		_ = os.Remove(temp)
		return WriteResult{}, err
	}
	afterInfo, afterErr := os.Lstat(backup)
	// fileidentity: Only report a new backup or a write. A metadata change alone does not show that qpdf wrote the backup.
	if afterErr == nil && (beforeErr != nil || !os.SameFile(beforeInfo, afterInfo) ||
		!afterInfo.ModTime().Equal(beforeInfo.ModTime()) || afterInfo.Size() != beforeInfo.Size()) {
		result.BackupOutput = backup
	}
	if err := os.Chmod(path, info.Mode().Perm()); err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not restore qpdf input permissions"}
	}
	return result, nil
}

func (c *Client) atomicWrite(ctx context.Context, req SimpleWriteReq, opts writeOptions, args []string) (WriteResult, error) {
	staged, err := stageOutput(req.Output)
	if err != nil {
		return WriteResult{}, err
	}
	defer staged.cleanup()
	if err := staged.closeForQPDF(opts.scrubJSON); err != nil {
		return WriteResult{}, err
	}
	path := staged.file.Name()
	result, err := c.runWrite(ctx, req, exitRules{jsonInputArg: opts.jsonInputArg}, req.Output, append(args, fileArg(path)))
	if err != nil {
		return WriteResult{}, err
	}
	if opts.scrubJSON {
		if err := scrubJSONFile(path); err != nil {
			return WriteResult{}, err
		}
	}
	if err := staged.publish(ctx, opts.pass1); err != nil {
		return WriteResult{}, err
	}
	return result, nil
}

func (c *Client) runWrite(ctx context.Context, req SimpleWriteReq, rules exitRules, output string, args []string) (WriteResult, error) {
	capture := discardOutput
	if req.Common.Progress {
		capture = smallOutput
	}
	raw, warnings, err := c.invoke(ctx, req.Common, req.Input, rules, capture, args...)
	if err != nil {
		return WriteResult{}, err
	}
	return WriteResult{Output: output, Warnings: warnings, Progress: writeProgress(req.Common, output, raw.stdout)}, nil
}

func missing(name string) *UsageError {
	return &UsageError{Name: name, Reason: name + " is required"}
}

// fileArg distinguishes relative paths from qpdf option operands and diagnostic prefixes.
func fileArg(path string) string {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return path
	}
	if _, explicit := strings.CutPrefix(path, "./"); explicit {
		return path
	}
	if _, parent := strings.CutPrefix(path, "../"); parent {
		return path
	}
	return "./" + path
}

func malformed(output string) *RuntimeError {
	return &RuntimeError{Reason: "qpdf returned malformed " + output}
}
