package client

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// feed runs qsv, with a file on its standard input or with an empty one. One call can run qsv several times.
// So it uses the program that Run checked, through the runner, instead of a new version probe for each run.
func (j *job) feed(p wrap.Program, stdin string, accept ...int) (wrap.Ended, error) {
	var in io.Reader = strings.NewReader("")
	if stdin != "" {
		f, err := os.Open(stdin)
		if err != nil {
			return wrap.Ended{}, &RuntimeError{Detail: err.Error()}
		}
		defer func() { _ = f.Close() }()
		in = f
	}
	work, cancel := context.WithTimeout(j.ctx, p.Timeout)
	defer cancel()
	stdout, stderr := runner.Capture{Limit: p.OutputLimit}, runner.Capture{Limit: p.OutputLimit}
	program := runner.Program{Path: j.qsv, Args: p.Args, Env: runner.Environ(os.Environ(), p.Env), Stdin: in, Stdout: &stdout, Stderr: &stderr}
	switch {
	case p.Stdout != nil:
		program.Stdout = p.Stdout
	case p.DiscardStdout:
		program.Stdout = io.Discard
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
