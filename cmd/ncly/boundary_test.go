package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/runner"
)

// boundaryHook returns the boundary hook of record support that
// NCLY_TEST_BOUNDARY asks for, which only the test binary reads: none when
// it is empty. A boundary name, such as after-intent, kills the process
// with SIGKILL at that boundary, as a crash would. <boundary>@<n> kills at
// its n-th time, such as after-intent@2. pause:<boundary> writes $WORK/paused
// at that boundary, then waits 2 seconds, so a scenario can send a signal
// there.
func boundaryHook(name string) func(string) {
	if name == "" {
		return nil
	}
	pause, paused := strings.CutPrefix(name, "pause:")
	kill, count := name, 1
	if before, n, found := strings.Cut(name, "@"); found {
		kill = before
		count, _ = strconv.Atoi(n)
	}
	seen := 0
	return func(at string) {
		switch {
		case paused && at == pause:
			_ = os.WriteFile(filepath.Join(os.Getenv("WORK"), "paused"), nil, 0o644)
			time.Sleep(2 * time.Second)
		case at == kill:
			if seen++; seen == count {
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				select {}
			}
		}
	}
}

// timeoutAt returns a timeout that ends once the file name exists in $WORK,
// whatever its duration, then writes $WORK/expired. A real timeout also
// counts the Codex check and the durable writes of the record. On a busy
// machine, it can end before the state that a scenario proves. Without the
// file, the call ends after a minute, for another cause than its timeout.
func timeoutAt(name string) func(context.Context, time.Duration, error) (context.Context, context.CancelFunc) {
	return func(parent context.Context, _ time.Duration, cause error) (context.Context, context.CancelFunc) {
		bounded, stop := context.WithTimeout(parent, time.Minute)
		ctx, end := context.WithCancelCause(bounded)
		go func() {
			for ; ctx.Err() == nil; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(os.Getenv("WORK"), name)); err == nil {
					end(cause)
					if errors.Is(context.Cause(ctx), cause) {
						_ = os.WriteFile(filepath.Join(os.Getenv("WORK"), "expired"), nil, 0o644)
					}
					return
				}
			}
		}()
		return ctx, func() { end(context.Canceled); stop() }
	}
}

// stopAt returns a wait before a force-stop that ends once a file exists in
// $WORK, whatever its duration. On a busy machine, the real wait can end before
// the state that a scenario proves. <file>@<duration>, such as survived@13s,
// ends only the waits of that duration. Every other wait stays real, so the
// runner of ncly and that of its provider keep different ends. Each wait
// appends its duration to $WORK/stops, so the scenario still checks it. Without
// the file, the wait ends after a minute, so a scenario that never expects it
// can name a file that nothing writes.
func stopAt(name string) func(start time.Time, wait time.Duration) <-chan time.Time {
	product := runner.ForceStopAfter
	name, only, _ := strings.Cut(name, "@")
	return func(start time.Time, wait time.Duration) <-chan time.Time {
		if f, err := os.OpenFile(filepath.Join(os.Getenv("WORK"), "stops"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.WriteString(wait.String() + "\n")
			_ = f.Close()
		}
		if only != "" && only != wait.String() {
			return product(start, wait)
		}
		ended := make(chan time.Time, 1)
		go func() {
			for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(os.Getenv("WORK"), name)); err == nil {
					break
				}
			}
			ended <- time.Now()
		}()
		return ended
	}
}
