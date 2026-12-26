package client

import (
	"context"
	"io"
	"os"
	"slices"

	"github.com/creack/pty"
	"golang.org/x/term"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// screen is the terminal that fastfetch draws an image for. Its cells have 10 by
// 20 pixels. It has room for the largest logo and a report beside it.
var screen = pty.Winsize{Rows: 1000, Cols: 1000, X: 10_000, Y: 20_000}

// draw runs fastfetch on a pseudo-terminal of its own, because it draws no image
// into a pipe. sdk/wrap gives a program no terminal, so this one call uses
// sdk/runner. The terminal of the user never reaches fastfetch. It returns what
// fastfetch prints on the terminal, and its messages.
func (c Client) draw(ctx context.Context, config string, args ...string) (report, messages []byte, err error) {
	checked, problem := wrap.Check(ctx, c.Call, c.program())
	if problem != nil {
		return nil, nil, &WrapOutcomeError{Outcome: *problem}
	}
	master, slave, err := pty.Open()
	if err != nil {
		return nil, nil, runtimeError()
	}
	defer func() { _ = master.Close() }()
	if _, err := term.MakeRaw(int(slave.Fd())); err != nil || pty.Setsize(slave, &screen) != nil {
		_ = slave.Close()
		return nil, nil, runtimeError()
	}
	out := runner.Capture{Limit: outputLimit}
	read := make(chan struct{})
	go func() {
		defer close(read)
		// The read ends with an error on Linux once no program holds the terminal.
		_, _ = io.Copy(&out, master)
	}()
	stderr := runner.Capture{Limit: configLimit}
	result, err := runner.Run(ctx, runner.Program{
		Path: checked.Path, Args: slices.Concat([]string{"--config", config}, args), Env: runner.Environ(os.Environ(), nil),
		Stdout: slave, Stderr: &stderr, Terminal: true, Limit: runTimeout,
	})
	_ = slave.Close()
	<-read
	switch {
	case ctx.Err() != nil:
		return nil, nil, &WrapOutcomeError{Outcome: contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
	case err != nil, result.TimedOut, result.Signal != nil, out.Over():
		return nil, nil, runtimeError()
	case result.Exit != 0:
		return nil, nil, mapStderr(stderr.Bytes())
	}
	return out.Bytes(), stderr.Bytes(), nil
}
