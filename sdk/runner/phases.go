package runner

import "fmt"

// A run moves through phases once its program has started, and next is the
// one function that moves it. In each phase, Run waits for an event and
// asks next for the move. Then it does the work of the phase that the move
// reaches. So the table moves alone holds these choices of how a program
// ends:
//
//   - whether an end of ctx stops the program
//   - whether the program gets Cleanup or SIGKILL at once
//   - until when the runner reads its streams
//
// verification/runner/Runner.tla holds the same table, and TLC checks its
// rules. Past mistakes of this kind are class K04 of the census, such as
// #188, where a deadline after the exit turned exit 0 into SIGTERM.
type phase uint8

const (
	// running: the program runs.
	running phase = iota
	// settling: the program exited, and a Ctrl-C that reached it may still
	// reach ncly within the settle wait.
	settling
	// stopping: an end of ctx stops the program and every descendant: its
	// signal, then Cleanup, then SIGKILL to what still runs.
	stopping
	// killing: SIGKILL at once, because the limit passed, or because an end
	// of ctx stops a completion list.
	killing
	// draining: the runner reads the streams until DrainLimit after the exit.
	draining
	// reading: a completion list with a limit reads its streams until that
	// limit, then the runner kills what still runs.
	reading
	// done: Run returns its result.
	done
)

// event is what happens to a run while it waits in a phase.
type event uint8

const (
	exited    event = iota // the program exited
	signalled              // a signal ended ctx
	cancelled              // ctx ended for another reason, such as a deadline
	expired                // the program still ran at its Limit
	settled                // the settle wait passed after the exit
	cleaned                // the program exited after the signal, or Cleanup ended
	killed                 // the program exited after SIGKILL
	drained                // each stream ended, or its deadline passed
)

// guard is the kind of program that a move applies to.
type guard uint8

const (
	always     guard = iota
	ordinary         // any program but a completion list
	completion       // a completion list, as Program.Completion marks it
	toLimit          // a completion list with a Limit
	fromExit         // any other program
)

// mark is what a move writes to the result.
type mark uint8

const (
	unmarked mark = iota
	stops         // the end of ctx stops the program: Result.Signal
	timesOut      // Result.TimedOut
)

// move is one row of the transition table.
type move struct {
	from phase
	on   event
	when guard
	to   phase
	mark mark
}

// moves is the transition table of a run. For each phase and event, the
// guards of its rows never overlap, and they cover every program.
var moves = []move{
	{running, exited, always, settling, unmarked},
	{running, signalled, ordinary, stopping, stops},
	{running, signalled, completion, killing, stops},
	{running, cancelled, ordinary, stopping, stops},
	{running, cancelled, completion, killing, stops},
	{running, expired, always, killing, timesOut},
	{settling, signalled, ordinary, stopping, stops},
	{settling, signalled, completion, killing, stops},
	{settling, cancelled, toLimit, reading, unmarked},
	{settling, cancelled, fromExit, draining, unmarked},
	{settling, settled, toLimit, reading, unmarked},
	{settling, settled, fromExit, draining, unmarked},
	{stopping, cleaned, always, draining, unmarked},
	{killing, killed, always, done, unmarked},
	{draining, drained, always, done, unmarked},
	{reading, drained, always, done, unmarked},
}

// policy is what Program sets that the guards read.
type policy struct{ completion, limited bool }

func policyOf(p Program) policy { return policy{completion: p.Completion, limited: p.Limit > 0} }

func (g guard) holds(o policy) bool {
	switch g {
	case ordinary:
		return !o.completion
	case completion:
		return o.completion
	case toLimit:
		return o.completion && o.limited
	case fromExit:
		return !o.completion || !o.limited
	}
	return true
}

// next returns the move that e makes from p for a program of policy o.
// Run waits only for the events that the table lists for its phase, so a
// missing move is a bug of Run, and next panics.
func next(p phase, e event, o policy) move {
	for _, m := range moves {
		if m.from == p && m.on == e && m.when.holds(o) {
			return m
		}
	}
	panic(fmt.Sprintf("runner: no move from phase %d on event %d", p, e))
}
