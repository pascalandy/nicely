package providertest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/runner"
)

// CancelCase describes one portable cancellation check against a provider handler or client.
// Marker is a file path that the fake child creates once work begins.
// Signal is syscall.SIGINT or syscall.SIGTERM.
// Paths lists files or folders that must stay unchanged after cancellation.
type CancelCase struct {
	Marker string
	Signal os.Signal
	Want   contract.Verdict
	Paths  []string
}

// Cancels runs work with a cancellable context, waits portably for c.Marker
// in at most 10 checks, delivers c.Signal, and verifies the verdict and
// protected paths. It returns the resulting outcome for caller assertions.
func Cancels(t *testing.T, r contract.Registry, c CancelCase, run func(ctx context.Context) contract.Outcome) contract.Outcome {
	t.Helper()
	if c.Marker == "" || c.Signal == nil || run == nil {
		t.Fatal("providertest.Cancels requires Marker, Signal, and run")
	}
	defer platform.PreserveSubreaper()()
	before, err := snapshotFiles(c.Paths, false)
	if err != nil {
		t.Fatalf("snapshot protected paths before cancel: %v", err)
	}
	ctx, cancel := context.WithCancelCause(t.Context())
	done := make(chan struct{})
	var closeDone sync.Once
	stopWatcher := func() { closeDone.Do(func() { close(done) }) }
	var wg sync.WaitGroup
	t.Cleanup(func() { cancel(nil) })
	t.Cleanup(wg.Wait)
	t.Cleanup(stopWatcher)

	var startErr error
	wg.Go(func() {
		delay := 10 * time.Millisecond
		for range 10 {
			timer := time.NewTimer(delay)
			select {
			case <-done:
				timer.Stop()
				startErr = errors.New("command returned before child created startup marker")
				return
			case <-ctx.Done():
				timer.Stop()
				startErr = fmt.Errorf("context ended before startup marker: %w", context.Cause(ctx))
				return
			case <-timer.C:
			}
			_, statErr := os.Stat(c.Marker)
			if statErr == nil {
				cancel(runner.SignalCause{Signal: c.Signal})
				return
			}
			if !errors.Is(statErr, fs.ErrNotExist) {
				startErr = fmt.Errorf("stat startup marker: %w", statErr)
				cancel(startErr)
				return
			}
			delay = min(delay*2, time.Second)
		}
		startErr = errors.New("child did not create startup marker within 10 checks")
		cancel(startErr)
	})

	out := run(ctx)
	stopWatcher()
	wg.Wait()
	if startErr != nil {
		t.Fatal(startErr)
	}
	got, err := refusalVerdict(r, out)
	if err != nil {
		t.Fatalf("invalid cancel outcome: %v", err)
	}
	if got != c.Want {
		t.Fatalf("cancel verdict = %#v, want %#v (errors=%+v)", got, c.Want, out.Errors)
	}
	after, err := snapshotFiles(c.Paths, false)
	if err != nil {
		t.Fatalf("snapshot protected paths after cancel: %v", err)
	}
	if !maps.Equal(before, after) {
		t.Fatalf("cancelled run modified protected paths %v", c.Paths)
	}
	return out
}
