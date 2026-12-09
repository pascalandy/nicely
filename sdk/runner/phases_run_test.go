package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// TestRunTakesEachMove runs a real program along a path to each move of the
// table, and on to the result. The path comes from the walk. The program,
// ctx, and limit make its events happen in that order. The result must be
// what the path predicts:
//
//   - the signal of a stop, and the timeout
//   - exit 0 when the program exited first, 137 after SIGKILL, or 128 plus
//     the signal after a stop
//
// The cases never run in parallel, because Run signals every descendant of
// the test binary.
func TestRunTakesEachMove(t *testing.T) {
	paths := map[move][]event{}
	policyOf := map[move]policy{}
	walk(func(path []event, from runState, m move, to runState) {
		if _, ok := paths[m]; ok {
			return
		}
		// Finish the run with the events of the runner alone.
		for to.at != done {
			e := eventsOf(to.at)[0]
			to, _ = take(to, e)
			path = append(path, e)
		}
		paths[m], policyOf[m] = path, from.o
	})
	for _, m := range moves {
		path, o := paths[m], policyOf[m]
		t.Run(fmt.Sprintf("%s/%s/%s", phaseNames[m.from], eventNames[m.on], guardNames[m.when]), func(t *testing.T) {
			got := runPath(t, path, o)
			want := predict(path, o)
			if got.Exit != want.Exit || got.Signal != want.Signal || got.TimedOut != want.TimedOut {
				t.Fatalf("Run along %v for %+v returned %+v, want %+v", names(path), o, got, want)
			}
		})
	}
}

// predict returns the result of a run along path, from the path alone.
func predict(path []event, o policy) Result {
	var want Result
	s := runState{at: running, o: o, signal: exited, visited: 1 << running}
	for _, e := range path {
		s, _ = take(s, e)
	}
	switch s.signal {
	case signalled:
		want.Signal = os.Interrupt
	case cancelled:
		want.Signal = syscall.SIGTERM
	}
	want.TimedOut = s.timedOut
	switch {
	case path[0] == exited:
		want.Exit = 0
	case s.saw(killing):
		want.Exit = 128 + int(syscall.SIGKILL)
	default:
		want.Exit = 128 + int(want.Signal.(syscall.Signal))
	}
	return want
}

// runPath runs a program so that the events of path from outside the runner
// happen in their order. These events are the exit, an end of ctx, and the
// limit.
func runPath(t *testing.T, path []event, o policy) Result {
	t.Helper()
	var outside []event
	for _, e := range path {
		if slices.Contains([]event{exited, signalled, cancelled, expired}, e) {
			outside = append(outside, e)
		}
	}
	p := Program{Path: "/bin/sh", Completion: o.completion}
	if o.limited {
		p.Limit = time.Hour
	}
	end := func(cancel context.CancelCauseFunc, e event) {
		if e == signalled {
			cancel(SignalCause{Signal: os.Interrupt})
		} else {
			cancel(nil)
		}
	}
	var result Result
	var err error
	switch {
	case slices.Equal(outside, []event{exited}):
		p.Args = []string{"-c", "exit 0"}
		result, err = Run(context.Background(), p)
	case len(outside) == 2 && outside[0] == exited:
		// synctest stops its clock while the program runs, so ctx ends a
		// millisecond after the exit, within the settle wait.
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancelCause(context.Background())
			time.AfterFunc(time.Millisecond, func() { end(cancel, outside[1]) })
			p.Args = []string{"-c", "exit 0"}
			result, err = Run(ctx, p)
		})
	case slices.Equal(outside, []event{expired}):
		p.Limit = 50 * time.Millisecond
		p.Args = []string{"-c", "exec sleep 30"}
		result, err = Run(context.Background(), p)
	case len(outside) == 1:
		// ctx ends once the program has written its ready file, so it runs.
		ready := filepath.Join(t.TempDir(), "ready")
		ctx, cancel := context.WithCancelCause(context.Background())
		defer cancel(nil)
		go func() {
			for _, err := os.Stat(ready); err != nil; _, err = os.Stat(ready) {
				time.Sleep(5 * time.Millisecond)
			}
			end(cancel, outside[0])
		}()
		p.Args = []string{"-c", `touch "$1"; exec sleep 30`, "sh", ready}
		result, err = Run(ctx, p)
	default:
		t.Fatalf("no program makes the events %v happen", names(outside))
	}
	if err != nil {
		t.Fatal(err)
	}
	return result
}
