// Package client runs mpv and maps its outputs and IPC responses to typed values.
package client

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	playTimeout     = time.Duration(0)
	runTimeout      = 120 * time.Second
	listTimeout     = 15 * time.Second
	inspectTimeout  = 30 * time.Second
	largeOutputSize = 8_000_000
)

type outputMode uint8

const (
	smallOutput outputMode = iota
	largeOutput
)

// Client wraps the mpv executable and its JSON IPC protocol.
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

// HeadlessBaseArgs isolates mpv from user configs, scripts, built-in Lua hooks, stdin reads, and status-line noise.
func HeadlessBaseArgs() []string {
	return []string{
		"--no-config",
		"--load-scripts=no",
		"--ytdl=no",
		"--osc=no",
		"--osd-bar=no",
		"--load-auto-profiles=no",
		"--load-stats-overlay=no",
		"--load-console=no",
		"--load-commands=no",
		"--load-select=no",
		"--load-context-menu=no",
		"--load-positioning=no",
		"--input-terminal=no",
		"--no-msg-color",
		"--term-status-msg=",
	}
}

// CheckProgram verifies mpv before returning a write plan or running a dry run.
func (c *Client) CheckProgram(ctx context.Context) error {
	env := map[string]string{"LC_ALL": "C"}
	if c.call != nil {
		if req, declared := c.call.Requirement("mpv"); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, wrap.Program{
				Name: "mpv", Args: req.ProbeArgs(), Env: env,
				Timeout: wrap.ProbeLimit, DiscardStdout: true,
			}, func(wrap.Ended) contract.Outcome {
				decoded = true
				return contract.Outcome{}
			})
			if !decoded {
				return &WrapOutcomeError{Outcome: outcome}
			}
			return nil
		}
	}
	var requirement contract.Requirement
	if len(c.manifest) != 0 {
		m, err := contract.ParseManifest(c.manifest, "")
		if err != nil {
			return err
		}
		requirement = m.Requirements["mpv"]
	}
	found, err := runner.CheckProgram(ctx, "mpv", requirement, runner.Environ(os.Environ(), env), wrap.ProbeLimit)
	if found.Signal != nil {
		return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return nil
	}
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		problem.Message = c.call.Printer.T("mpv.error.prerequisite")
		problem.Hint = c.call.Printer.T("mpv.hint.prerequisite", map[string]any{"Version": requirement.Version})
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}

func (c *Client) invoke(ctx context.Context, input string, mode exitMode, outMode outputMode, timeout time.Duration, args ...string) (rawResult, error) {
	limit := wrap.OutputLimit
	if outMode == largeOutput {
		limit = largeOutputSize
	}
	p := wrap.Program{
		Name:        "mpv",
		Args:        args,
		Env:         map[string]string{"LC_ALL": "C"},
		Input:       input,
		Timeout:     timeout,
		OutputLimit: limit,
	}
	var raw rawResult
	var err error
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
		return rawResult{}, err
	}
	return raw, mapExit(mode, raw)
}

func (c *Client) invokeWithStdin(ctx context.Context, input string, stdin io.Reader, mode exitMode, outMode outputMode, timeout time.Duration, args ...string) (rawResult, error) {
	if stdin == nil {
		return c.invoke(ctx, input, mode, outMode, timeout, args...)
	}
	if err := c.CheckProgram(ctx); err != nil {
		return rawResult{}, err
	}
	path, err := exec.LookPath("mpv")
	if err != nil {
		outcome := contract.Outcome{Errors: []contract.Problem{{Code: contract.PrereqMissing}}}
		return rawResult{}, &WrapOutcomeError{Outcome: outcome}
	}
	limit := wrap.OutputLimit
	if outMode == largeOutput {
		limit = largeOutputSize
	}
	stdout := runner.Capture{Limit: limit}
	stderr := runner.Capture{Limit: limit}
	result, err := runner.Run(ctx, runner.Program{
		Path:   path,
		Args:   args,
		Env:    runner.Environ(os.Environ(), map[string]string{"LC_ALL": "C"}),
		Stdin:  stdin,
		Stdout: &stdout,
		Stderr: &stderr,
		Limit:  timeout,
	})
	switch {
	case err != nil:
		return rawResult{}, &RuntimeError{Reason: "could not start mpv with piped stdin"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "mpv timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "mpv stdout exceeded output limit"}
	}
	raw := rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	return raw, mapExit(mode, raw)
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
		return rawResult{}, &RuntimeError{Reason: "could not start mpv"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "mpv timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "mpv stdout exceeded output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}
