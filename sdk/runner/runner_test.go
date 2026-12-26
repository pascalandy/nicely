package runner_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pascalandy/nicely/sdk/runner"
)

// TestRunNeverStartsAProgramOnceCtxEnded proves that a signal that came
// before the start stops the program from running at all.
func TestRunNeverStartsAProgramOnceCtxEnded(t *testing.T) {
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(runner.SignalCause{Signal: os.Interrupt})
	started := filepath.Join(t.TempDir(), "started")
	result, err := runner.Run(ctx, runner.Program{Path: "/bin/sh", Args: []string{"-c", "touch " + started}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Exit != -1 || result.Signal != os.Interrupt {
		t.Fatalf("Run returned %+v, want exit -1 and the interrupt", result)
	}
	if _, err := os.Stat(started); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the program ran: %v", err)
	}
}

// TestRunStopsAfterTheExitOnlyForASignal proves that, once the program has
// exited, only a signal that ends ctx during the settle wait stops it. Such a
// signal is a Ctrl-C that reaches the program and ncly together. A deadline
// or a plain cancellation that ends ctx then keeps the program's own result
// (#188). synctest makes the order certain. Its clock stands still while the
// program runs, because the wait for the exit is a system call. So ctx ends a
// millisecond after the exit, while Run waits 25 ms for a signal.
func TestRunStopsAfterTheExitOnlyForASignal(t *testing.T) {
	cases := []struct {
		name string
		// ctx returns a context that ends a millisecond after Run starts.
		ctx  func(t *testing.T) context.Context
		want os.Signal
	}{
		{"deadline", func(t *testing.T) context.Context {
			ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
			t.Cleanup(cancel)
			return ctx
		}, nil},
		{"cancel", func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			time.AfterFunc(time.Millisecond, cancel)
			return ctx
		}, nil},
		{"signal", func(t *testing.T) context.Context {
			ctx, cancel := context.WithCancelCause(context.Background())
			time.AfterFunc(time.Millisecond, func() { cancel(runner.SignalCause{Signal: os.Interrupt}) })
			return ctx
		}, os.Interrupt},
	}
	for _, mode := range []struct {
		limit      time.Duration
		completion bool
	}{{0, false}, {time.Hour, false}, {time.Hour, true}} {
		for _, c := range cases {
			t.Run(fmt.Sprintf("%s/limit=%v/completion=%v", c.name, mode.limit, mode.completion), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx := c.ctx(t)
					result, err := runner.Run(ctx, runner.Program{Path: "/bin/sh", Args: []string{"-c", "exit 0"}, Limit: mode.limit, Completion: mode.completion})
					if err != nil {
						t.Fatal(err)
					}
					if ctx.Err() == nil {
						t.Fatal("Run returned before ctx ended")
					}
					if result.Exit != 0 || result.Signal != c.want || result.TimedOut {
						t.Fatalf("Run returned %+v, want exit 0 and the signal %v", result, c.want)
					}
				})
			})
		}
	}
}

// TestRunStopsAProgramThatRunsAtTheDeadline proves that a deadline that
// ends ctx before the program exits stops it: Run sends SIGTERM, or SIGKILL
// for completion, and reports SIGTERM. The program ends only on a signal,
// so the deadline came first.
func TestRunStopsAProgramThatRunsAtTheDeadline(t *testing.T) {
	for _, c := range []struct {
		name       string
		limit      time.Duration
		completion bool
		killed     syscall.Signal
	}{
		{"ordinary", 0, false, syscall.SIGTERM},
		{"limited", time.Hour, false, syscall.SIGTERM},
		{"completion", time.Hour, true, syscall.SIGKILL},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
			defer cancel()
			result, err := runner.Run(ctx, runner.Program{Path: "/bin/sh", Args: []string{"-c", "exec sleep 30"}, Limit: c.limit, Completion: c.completion})
			if err != nil {
				t.Fatal(err)
			}
			if result.Signal != syscall.SIGTERM || result.Exit != 128+int(c.killed) {
				t.Fatalf("Run returned %+v, want SIGTERM and exit %d", result, 128+int(c.killed))
			}
		})
	}
}

// TestRunKillsWhatHoldsAStreamWhenCleanupEnds proves that draining never
// delays SIGKILL. A descendant that ignores SIGTERM and holds a stdout pipe
// dies once cleanup ends, before the drain limit.
func TestRunKillsWhatHoldsAStreamWhenCleanupEnds(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux reaches the descendant once the program exits")
	}
	cleanup := runner.Cleanup
	runner.Cleanup = 300 * time.Millisecond
	t.Cleanup(func() { runner.Cleanup = cleanup })
	// Once SIGKILL ends the holder, the copy finds the end of the stream. At the
	// drain limit, Run closes the stream first, and the copy gets an error. A
	// SIGKILL that waits for that limit always comes too late. On a busy machine,
	// a SIGKILL can also be late, so one run that finds the end is the proof.
	var err error
	for range 5 {
		if err = runHeldStream(t); err == nil {
			return
		}
	}
	t.Fatalf("the copy ended with %v, so SIGKILL waited for the drain limit", err)
}

// endedCopy keeps what a program writes, and the error that ended the copy.
type endedCopy struct {
	bytes.Buffer
	err error
}

func (c *endedCopy) ReadFrom(r io.Reader) (int64, error) {
	n, err := c.Buffer.ReadFrom(r)
	c.err = err
	return n, err
}

// runHeldStream ends a program whose child holds its stdout and ignores the
// signal, and returns the error that ended the copy of that stdout.
func runHeldStream(t *testing.T) error {
	t.Helper()
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	fdKind := filepath.Join(dir, "fdkind")
	script := `if [ -p /dev/fd/1 ]; then echo pipe >"$2"; else echo notpipe >"$2"; fi; echo held; trap 'exit 0' TERM; (trap '' TERM; touch "$1"; exec sleep 30) & wait`
	ctx, cancel := context.WithCancelCause(context.Background())
	done := make(chan struct{})
	defer close(done)
	go func() {
		for _, err := os.Stat(ready); err != nil; _, err = os.Stat(ready) {
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
		cancel(runner.SignalCause{Signal: syscall.SIGTERM})
	}()
	var out endedCopy
	result, err := runner.Run(ctx, runner.Program{Path: "/bin/sh", Args: []string{"-c", script, "sh", ready, fdKind}, Stdout: &out})
	if err != nil || result.Signal != syscall.SIGTERM {
		t.Fatalf("Run returned %+v and %v", result, err)
	}
	kind, err := os.ReadFile(fdKind)
	if err != nil {
		t.Fatal(err)
	}
	if string(kind) != "pipe\n" {
		t.Fatalf("stdout kind is %q, want pipe", string(kind))
	}
	if out.String() != "held\n" {
		t.Fatalf("stdout buffer got %q, want %q", out.String(), "held\n")
	}
	return out.err
}
