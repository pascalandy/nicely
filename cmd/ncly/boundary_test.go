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

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
	"github.com/pascalandy/nicely/testdata/providers/hello"
)

// helloExternal is the hello fixture as an external provider. The timeout of
// the program that hello count wraps ends as NCLY_TEST_TIMEOUT_AT asks.
func helloExternal() {
	shortCleanup()
	if name := os.Getenv("NCLY_TEST_TIMEOUT_AT"); name != "" {
		wrap.WithTimeout = timeoutAt(name)
	}
	provider.Main(hello.Provider)
}

// boundaryHook returns the boundary hook of record support that
// NCLY_TEST_BOUNDARY asks for, which only the test binary reads: none when
// it is empty. A boundary name, such as after-intent, kills the process
// with SIGKILL at that boundary, as a crash would. <boundary>@<n> kills at
// its n-th time, such as after-intent@2. pause:<boundary>@<file> writes
// $WORK/paused at that boundary, then waits until $WORK/<file> exists, so a
// scenario can send a signal there. It panics when the file has not come after a
// minute, because the call would then prove nothing.
func boundaryHook(name string) func(string) {
	if name == "" {
		return nil
	}
	pause, paused := strings.CutPrefix(name, "pause:")
	pause, until, _ := strings.Cut(pause, "@")
	if paused && until == "" {
		panic("NCLY_TEST_BOUNDARY: a pause needs the file that ends it: pause:<boundary>@<file>")
	}
	kill, count := name, 1
	if before, n, found := strings.Cut(name, "@"); found {
		kill = before
		count, _ = strconv.Atoi(n)
	}
	seen := 0
	return func(at string) {
		switch {
		case paused && at == pause:
			_ = os.WriteFile(inWork("paused"), nil, 0o644)
			if !awaitFile(context.Background(), inWork(until)) {
				panic("NCLY_TEST_BOUNDARY: " + until + " did not come within a minute")
			}
		case at == kill:
			if seen++; seen == count {
				_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
				select {}
			}
		}
	}
}

// inWork returns the path of the file name in $WORK.
func inWork(name string) string { return filepath.Join(os.Getenv("WORK"), name) }

// awaitFile waits until the file at path exists, and reports false when ctx
// ends or a minute passes first.
func awaitFile(ctx context.Context, path string) bool {
	for end := time.Now().Add(time.Minute); ctx.Err() == nil && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

// noteSignal makes start also write $WORK/signalled after a signal, so a pause
// can end at that state. By then, the signal has ended the context that the
// handler got, and the one that start returned.
func noteSignal(start func(context.Context, time.Duration, error) (context.Context, context.CancelFunc)) func(context.Context, time.Duration, error) (context.Context, context.CancelFunc) {
	return func(signals context.Context, limit time.Duration, cause error) (context.Context, context.CancelFunc) {
		ctx, cancel := start(signals, limit, cause)
		context.AfterFunc(signals, func() {
			<-ctx.Done()
			noteSignalled()
		})
		return ctx, cancel
	}
}

func noteSignalled() { _ = os.WriteFile(inWork("signalled"), nil, 0o644) }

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
			if !awaitFile(ctx, inWork(name)) {
				return
			}
			end(cause)
			if errors.Is(context.Cause(ctx), cause) {
				_ = os.WriteFile(inWork("expired"), nil, 0o644)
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
		if f, err := os.OpenFile(inWork("stops"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.WriteString(wait.String() + "\n")
			_ = f.Close()
		}
		if only != "" && only != wait.String() {
			return product(start, wait)
		}
		ended := make(chan time.Time, 1)
		go func() {
			awaitFile(context.Background(), inWork(name))
			ended <- time.Now()
		}()
		return ended
	}
}
