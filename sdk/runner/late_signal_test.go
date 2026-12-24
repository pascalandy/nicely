package runner_test

import (
	"context"
	"os"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pascalandy/nicely/sdk/runner"
)

// TestRunWaitsLongerWhenASignalEndedTheProgram proves the longer settle wait
// of a program whose exit code says that a signal ended it. A Ctrl-C reached
// such a program and ncly together, but ncly saw its copy too late. Core then
// answered RUNTIME instead of INTERRUPTED. Any other exit code keeps the short
// wait, so no ordinary command gets slower. The clock of synctest stands still
// while the program runs.
func TestRunWaitsLongerWhenASignalEndedTheProgram(t *testing.T) {
	const late = 100 * time.Millisecond
	for _, c := range []struct {
		name, script string
		apart        bool // without the terminal, in a session of its own
		sent         os.Signal
		exit         int
		want         os.Signal
		wait         time.Duration
	}{
		{"exit 130", "exit 130", false, os.Interrupt, 130, os.Interrupt, 0},
		{"exit 143", "exit 143", false, syscall.SIGTERM, 143, syscall.SIGTERM, 0},
		{"ended by the signal", "kill -INT $$", false, os.Interrupt, 130, os.Interrupt, 0},
		{"exit 0", "exit 0", false, os.Interrupt, 0, nil, 25 * time.Millisecond},
		{"exit 1", "exit 1", false, os.Interrupt, 1, nil, 25 * time.Millisecond},
		{"exit 130 without a signal", "exit 130", false, nil, 130, nil, 250 * time.Millisecond},
		{"exit 130 apart from the terminal", "exit 130", true, os.Interrupt, 130, nil, 25 * time.Millisecond},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancelCause(context.Background())
				defer cancel(nil)
				if c.sent != nil {
					time.AfterFunc(late, func() { cancel(runner.SignalCause{Signal: c.sent}) })
				}
				start := time.Now()
				result, err := runner.Run(ctx, runner.Program{Path: "/bin/sh", Args: []string{"-c", c.script}, Terminal: !c.apart})
				if err != nil {
					t.Fatal(err)
				}
				if result.Exit != c.exit || result.Signal != c.want {
					t.Errorf("Run returned %+v, want exit %d and the signal %v", result, c.exit, c.want)
				}
				if took := time.Since(start); c.wait != 0 && took != c.wait {
					t.Errorf("Run waited %v after the exit, want %v", took, c.wait)
				}
			})
		})
	}
}

// silentDone is a context whose end shows in Err alone. It stands for a select
// that finds both the end of ctx and its own timer ready, and takes the timer.
type silentDone struct{ context.Context }

func (silentDone) Done() <-chan struct{} { return nil }

// TestRunKeepsASignalThatTheTimerHides proves that Run looks at ctx once more
// when the settle wait passes. Without it, a signal that ncly already had
// could count as absent, and core answered RUNTIME.
func TestRunKeepsASignalThatTheTimerHides(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(context.Background())
		time.AfterFunc(time.Millisecond, func() { cancel(runner.SignalCause{Signal: os.Interrupt}) })
		result, err := runner.Run(silentDone{ctx}, runner.Program{Path: "/bin/sh", Args: []string{"-c", "exit 0"}})
		if err != nil || result.Exit != 0 || result.Signal != os.Interrupt {
			t.Fatalf("Run returned %+v, %v, want exit 0 and the interrupt", result, err)
		}
	})
}
