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
	programName    = "HandBrakeCLI"
	readTimeout    = 90 * time.Second
	encodeTimeout  = 0
	captureByteCap = 16_000_000
)

type streamMode uint8

const (
	keepStdout streamMode = iota
	discardStdout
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

// CheckProgram verifies HandBrakeCLI availability before a write plan returns.
func (c *Client) CheckProgram(ctx context.Context) error {
	env := map[string]string{"LC_ALL": "C"}
	if c.call != nil {
		if _, declared := c.call.Requirement(programName); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, wrap.Program{
				Name: programName, Args: []string{"--version"}, Env: env,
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
	var req contract.Requirement
	if len(c.manifest) != 0 {
		m, err := contract.ParseManifest(c.manifest, "")
		if err != nil {
			return err
		}
		req = m.Requirements[programName]
	}
	found, err := runner.CheckProgram(ctx, programName, req, runner.Environ(os.Environ(), env), wrap.ProbeLimit)
	if found.Signal != nil {
		return &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(found.Signal)}}
	}
	if err == nil && found.Verdict == runner.ProgramFound {
		return nil
	}
	problem := contract.Problem{Code: contract.PrereqMissing}
	if c.call != nil && c.call.Printer != nil {
		problem.Message = c.call.Printer.T("handbrake.error.prerequisite")
		problem.Hint = c.call.Printer.T("handbrake.hint.prerequisite")
	}
	if found.Install != nil {
		problem.Hint, problem.Next = strings.Join(found.Install, " "), found.Install
	}
	return &WrapOutcomeError{Outcome: contract.Outcome{Errors: []contract.Problem{problem}}}
}

func (c *Client) invoke(ctx context.Context, input string, mode exitMode, streams streamMode, args ...string) (rawResult, error) {
	timeout := readTimeout
	if mode == modeEncode || mode == modeQueue {
		timeout = encodeTimeout
	}
	// DiscardStdout prevents progress output from tripping sdk/wrap's limit (contract/wrap.md:26).
	p := wrap.Program{
		Name:          programName,
		Args:          args,
		Env:           map[string]string{"LC_ALL": "C"},
		Input:         input,
		Timeout:       timeout,
		OutputLimit:   captureByteCap,
		DiscardStdout: streams == discardStdout,
	}
	var (
		raw rawResult
		err error
	)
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
	if err := mapExit(mode, raw); err != nil {
		return rawResult{}, err
	}
	return raw, nil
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
		return rawResult{}, &RuntimeError{Reason: "could not start handbrake"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "handbrake timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "handbrake stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}

func malformed(what string) *RuntimeError {
	return &RuntimeError{Reason: "handbrake returned malformed " + what}
}
