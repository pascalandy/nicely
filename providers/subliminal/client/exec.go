// Package client runs subliminal and maps its output to typed results.
package client

import (
	"context"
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
	DefaultTimeout   = 120 * time.Second
	MaxTimeout       = time.Hour
	preflightTimeout = 15 * time.Second
	outputLimit      = 8_000_000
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

// subliminalEnv scrubs Click auto-envvar overrides while keeping provider/refiner plugin env vars.
func subliminalEnv() map[string]string {
	env := map[string]string{"LC_ALL": "C", "NO_COLOR": "1"}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		rest, ok := strings.CutPrefix(name, "SUBLIMINAL_")
		if !ok {
			continue
		}
		_, isProvider := strings.CutPrefix(rest, "PROVIDER_")
		_, isRefiner := strings.CutPrefix(rest, "REFINER_")
		if !isProvider && !isRefiner {
			env[name] = ""
		}
	}
	return env
}

// PreflightDownload validates babelfish languages, sed regexes, and Click config without network or writes.
func (c *Client) PreflightDownload(ctx context.Context, req DownloadRequest, plan DownloadPlan) error {
	tmp, err := os.MkdirTemp("", "ncly-subliminal-preflight-*")
	if err != nil {
		return &RuntimeError{MsgKey: "runtime_preflight_cache", Reason: "could not create preflight cache directory"}
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	args := buildPreflightArgs(req, plan, tmp)
	_, _, err = c.invoke(ctx, args, preflightTimeout, "")
	return err
}

func (c *Client) invoke(ctx context.Context, args []string, timeout time.Duration, input string) (rawResult, []string, error) {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	p := wrap.Program{
		Name:        "subliminal",
		Args:        args,
		Env:         subliminalEnv(),
		Input:       input,
		Timeout:     timeout,
		OutputLimit: outputLimit,
	}
	var (
		raw rawResult
		err error
	)
	useWrap := false
	if c.call != nil {
		_, useWrap = c.call.Requirement(p.Name)
	}
	if !useWrap {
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
	warnings, err := mapExit(raw)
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
	result, err := runner.Run(ctx, runner.Program{
		Path: path, Args: p.Args, Env: runner.Environ(os.Environ(), p.Env),
		Stdout: &stdout, Stderr: &stderr, Limit: p.Timeout,
	})
	switch {
	case err != nil:
		return rawResult{}, &RuntimeError{MsgKey: "runtime_start", Reason: "could not start subliminal"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{MsgKey: "runtime_timeout", Reason: "subliminal timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{MsgKey: "runtime_stdout_limit", Reason: "subliminal stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}
