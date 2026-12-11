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
	defaultTimeout  = 90 * time.Second
	largeOutputSize = 64_000_000
)

type outputMode uint8

const (
	discardOutput outputMode = iota
	smallOutput
	largeOutput
)

// Client invokes auto-editor and decodes its outputs into typed values.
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

type invokeOpts struct {
	input        string
	output       outputMode
	allowLicense bool
	timeout      time.Duration
}

func (c *Client) invoke(ctx context.Context, opts invokeOpts, args ...string) (rawResult, []string, error) {
	runArgs := append([]string(nil), args...)
	if opts.allowLicense {
		if keyFile, cleanup, err := c.writeOptionalLicenseFile(); err != nil {
			return rawResult{}, nil, err
		} else if keyFile != "" {
			defer cleanup()
			runArgs = append(runArgs, "--license-key", "@"+keyFile)
		}
	}
	timeout := opts.timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	p := wrap.Program{
		Name:          "auto-editor",
		Args:          runArgs,
		Env:           map[string]string{"LC_ALL": "C", "NO_COLOR": "1"},
		Input:         opts.input,
		Timeout:       timeout,
		OutputLimit:   wrap.OutputLimit,
		DiscardStdout: opts.output == discardOutput,
	}
	if opts.output == largeOutput {
		p.OutputLimit = largeOutputSize
	}
	var (
		raw rawResult
		err error
	)
	if c.call != nil {
		if _, declared := c.call.Requirement("auto-editor"); declared {
			decoded := false
			outcome := wrap.Run(ctx, *c.call, p, func(ended wrap.Ended) contract.Outcome {
				decoded = true
				raw = rawResult{exit: ended.Exit, stdout: ended.Stdout, stderr: ended.Stderr}
				return contract.Outcome{}
			})
			if !decoded {
				return rawResult{}, nil, &WrapOutcomeError{Outcome: outcome}
			}
		} else {
			raw, err = runDirect(ctx, p)
		}
	} else {
		raw, err = runDirect(ctx, p)
	}
	if err != nil {
		return rawResult{}, nil, err
	}
	warnings, err := mapExit(raw)
	return raw, warnings, err
}

func (c *Client) writeOptionalLicenseFile() (string, func(), error) {
	if c.call == nil {
		return "", nil, nil
	}
	key, problem := c.call.Key("autoeditor")
	if problem != nil || strings.TrimSpace(key) == "" {
		return "", nil, nil
	}
	f, err := os.CreateTemp("", "ncly-ae-lic-*")
	if err != nil {
		return "", nil, &RuntimeError{Reason: "could not create staged license file"}
	}
	name := f.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, &RuntimeError{Reason: "could not secure staged license file"}
	}
	if _, err := f.WriteString(strings.TrimSpace(key) + "\n"); err != nil {
		_ = f.Close()
		cleanup()
		return "", nil, &RuntimeError{Reason: "could not write staged license file"}
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, &RuntimeError{Reason: "could not close staged license file"}
	}
	return name, cleanup, nil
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
		return rawResult{}, &RuntimeError{Reason: "could not start auto-editor"}
	case result.Signal != nil:
		return rawResult{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case result.TimedOut:
		return rawResult{}, &RuntimeError{Reason: "auto-editor timed out"}
	case stdout.Over():
		return rawResult{}, &RuntimeError{Reason: "auto-editor stdout exceeded the output limit"}
	}
	return rawResult{exit: result.Exit, stdout: stdout.Bytes(), stderr: stderr.Bytes()}, nil
}

// safeFileArg prevents relative paths starting with '-' from parsing as flags.
func safeFileArg(path string) string {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return path
	}
	if _, ok := strings.CutPrefix(path, "./"); ok {
		return path
	}
	if _, ok := strings.CutPrefix(path, "../"); ok {
		return path
	}
	if path[0] == '-' || path[0] == ':' {
		return "./" + path
	}
	return path
}

func malformed(kind string) *RuntimeError {
	return &RuntimeError{Reason: "auto-editor returned malformed " + kind}
}
