// Package client runs qpdf and maps its output to typed results.
package client

import (
	"context"
	"fmt"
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
	call *provider.Call
}

func New(call provider.Call) *Client {
	return &Client{call: &call}
}

func NewDirect() *Client {
	return &Client{}
}

func (c *Client) invoke(ctx context.Context, opts CommonOpts, input string, mode exitMode, output outputMode, operands ...string) (rawResult, []string, error) {
	args, err := BuildCommonArgs(opts)
	if err != nil {
		return rawResult{}, nil, err
	}
	args = append(args, operands...)
	var sensitive bool
	for _, arg := range args {
		if arg != "" && arg[0] == '@' {
			return rawResult{}, nil, &UsageError{Reason: "qpdf argument files are unsupported"}
		}
		if strings.IndexByte(arg, 0) >= 0 {
			return rawResult{}, nil, &UsageError{Reason: "qpdf arguments cannot contain a NUL byte"}
		}
		name, _, _ := strings.Cut(arg, "=")
		switch name {
		case "--password", "--password-file", "--encryption-file-password", "--owner-password", "--user-password":
			sensitive = true
		}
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
	warnings, err := mapExit(mode, raw)
	if opts.WarningExit0 {
		warnings = nil
	}
	return raw, warnings, err
}

func runDirect(ctx context.Context, p wrap.Program) (rawResult, error) {
	path, err := exec.LookPath(p.Name)
	if err != nil {
		outcome := contract.Outcome{Errors: []contract.Problem{{
			Code: contract.PrereqMissing, Message: "qpdf is unavailable on PATH",
		}}}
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
	Output   string
	Warnings []string
}

func (c *Client) write(ctx context.Context, req SimpleWriteReq, flags ...string) (WriteResult, error) {
	return c.writePDF(ctx, req, false, false, flags)
}

func (c *Client) writePDF(ctx context.Context, req SimpleWriteReq, empty, replace bool, flags []string) (WriteResult, error) {
	if empty && (req.Input != "" || replace) {
		return WriteResult{}, &UsageError{Name: "empty", Reason: "empty input cannot be combined with an input file or replace-input"}
	}
	if replace && req.Output != "" {
		return WriteResult{}, &UsageError{Name: "output", Reason: "replace-input takes no output file"}
	}
	if !empty && req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if !replace && req.Output == "" {
		return WriteResult{}, missing("output")
	}
	input := fileArg(req.Input)
	if empty {
		input = "--empty"
	}
	args := append([]string{input}, flags...)
	output := req.Output
	if replace {
		args = append(args, "--replace-input")
		output = req.Input
	} else {
		args = append(args, fileArg(output))
	}
	_, warnings, err := c.invoke(ctx, req.Common, req.Input, modeNormal, discardOutput, args...)
	if err != nil {
		return WriteResult{}, err
	}
	return WriteResult{Output: output, Warnings: warnings}, nil
}

func missing(name string) *UsageError {
	return &UsageError{Name: name, Reason: name + " is required"}
}

// fileArg keeps qpdf from treating a local filename as an option or argument file.
func fileArg(path string) string {
	if path != "" && (path[0] == '@' || path[0] == '-') {
		return "./" + path
	}
	return path
}

func malformed(output string) *RuntimeError {
	return &RuntimeError{Reason: "qpdf returned malformed " + output}
}

func writeAtomicBytes(dest string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(dest), ".qpdf-*")
	if err != nil {
		return err
	}
	name := f.Name()
	renamed := false
	defer func() {
		_ = f.Close()
		if !renamed {
			_ = os.Remove(name)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, dest); err != nil {
		return fmt.Errorf("install output: %w", err)
	}
	renamed = true
	return nil
}
