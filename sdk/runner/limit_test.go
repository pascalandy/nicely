package runner_test

import (
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/pascalandy/nicely/sdk/runner"
)

// slowCopy takes one byte each step, so a program that exited keeps the runner
// reading for as long as its bytes last.
type slowCopy struct{ step time.Duration }

func (slowCopy) Write(b []byte) (int, error) { return len(b), nil }

func (c slowCopy) ReadFrom(r io.Reader) (int64, error) {
	for n := int64(0); ; n++ {
		if _, err := io.ReadFull(r, make([]byte, 1)); err != nil {
			return n, nil
		}
		time.Sleep(c.step)
	}
}

// TestRunReadsACompletionListUntilItsLimit proves when Run stops reading a
// program that exited. For a completion list, that is its limit, and the drain
// limit adds nothing. For another program, it is the drain limit. The clock of
// synctest stands still while the program runs, and no busy machine slows it.
// So the times are exact, up to one step of the copy. The program also exits at
// its start on that clock, so completion_values proves that the limit counts
// before the exit.
func TestRunReadsACompletionListUntilItsLimit(t *testing.T) {
	const step = 10 * time.Millisecond
	for _, c := range []struct {
		name       string
		completion bool
		limit      time.Duration
		want       time.Duration
	}{
		{"a limit below the drain limit", true, time.Second, time.Second},
		{"a limit above the drain limit", true, 3 * time.Second, 3 * time.Second},
		{"an ordinary program", false, 3 * time.Second, runner.DrainLimit},
		{"an ordinary program whose limit passes during the drain", false, time.Second, runner.DrainLimit},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				// 4,000 bytes last 40 seconds.
				result, err := runner.Run(t.Context(), runner.Program{Path: "/bin/sh", Args: []string{"-c", "printf %4000s x"}, Stdout: slowCopy{step}, Limit: c.limit, Completion: c.completion})
				if err != nil || result != (runner.Result{}) {
					t.Fatalf("Run returned %+v and %v, want exit 0", result, err)
				}
				if took := time.Since(start); took < c.want || took > c.want+step {
					t.Errorf("Run read for %v, want %v", took, c.want)
				}
			})
		})
	}
}

// TestForceStopAfterCountsFromStart proves that the wait before a force-stop
// counts from its start, even when that start is past, as in cleanup.
func TestForceStopAfterCountsFromStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		time.Sleep(500 * time.Millisecond)
		<-runner.ForceStopAfter(start, 2*time.Second)
		if took := time.Since(start); took != 2*time.Second {
			t.Errorf("the wait ended %v after its start, want 2s", took)
		}
	})
}
