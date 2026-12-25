package client

import (
	"context"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// feed runs qsv with a file on its standard input. sdk/wrap gives an empty one, so this call uses the runner itself.
func (j *job) feed(p wrap.Program, stdin string, accept ...int) (wrap.Ended, error) {
	if stdin == "" {
		return j.exec(p, accept...)
	}
	found, problem := wrap.Check(j.ctx, j.call, p)
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	in, err := os.Open(stdin)
	if err != nil {
		return wrap.Ended{}, &RuntimeError{Detail: err.Error()}
	}
	defer func() { _ = in.Close() }()
	work, cancel := context.WithTimeout(j.ctx, p.Timeout)
	defer cancel()
	stdout, stderr := runner.Capture{Limit: p.OutputLimit}, runner.Capture{Limit: p.OutputLimit}
	program := runner.Program{Path: found.Path, Args: p.Args, Env: runner.Environ(os.Environ(), p.Env), Stdin: in, Stdout: &stdout, Stderr: &stderr}
	if p.Stdout != nil {
		program.Stdout = p.Stdout
	}
	result, err := runner.Run(work, program)
	switch {
	case j.ctx.Err() != nil:
		return wrap.Ended{}, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(j.ctx))}}
	case err != nil:
		return wrap.Ended{}, &RuntimeError{Detail: err.Error()}
	case result.Signal != nil:
		return wrap.Ended{}, &RuntimeError{Detail: "qsv reached its time limit"}
	case stdout.Over():
		return wrap.Ended{}, &RuntimeError{Detail: "the answer of qsv is too large"}
	}
	return j.judge(wrap.Ended{Exit: result.Exit, Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}, accept)
}
