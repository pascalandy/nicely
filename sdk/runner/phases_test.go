package runner

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The names of the model verification/runner/Runner.tla for each constant
// of phases.go.
var (
	phaseNames = []string{"running", "settling", "stopping", "killing", "draining", "reading", "done"}
	eventNames = []string{"exited", "signalled", "cancelled", "expired", "settled", "cleaned", "killed", "drained"}
	guardNames = []string{"always", "ordinary", "completion", "toLimit", "fromExit"}
	markNames  = []string{"unmarked", "stops", "timesOut"}
	policies   = []policy{{false, false}, {false, true}, {true, false}, {true, true}}
)

// TestMovesAreTheModel proves that the table of Run is the table that TLC
// checks: a change of either fails until both say the same.
func TestMovesAreTheModel(t *testing.T) {
	if len(phaseNames) != int(done)+1 || len(eventNames) != int(drained)+1 || len(guardNames) != int(fromExit)+1 || len(markNames) != int(timesOut)+1 {
		t.Fatal("phases_test.go names each constant of phases.go: add the name of a new one")
	}
	spec, err := os.ReadFile(filepath.Join("..", "..", "verification", "runner", "Runner.tla"))
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)\nMoves == \{\n(.*?)\n\}\n`).FindSubmatch(spec)
	if block == nil {
		t.Fatal("Runner.tla defines no Moves")
	}
	row := regexp.MustCompile(`\[from \|-> "(\w+)", on \|-> "(\w+)", when \|-> "(\w+)", to \|-> "(\w+)", mark \|-> "(\w+)"\]`)
	var model, code []string
	for _, r := range row.FindAllStringSubmatch(string(block[1]), -1) {
		model = append(model, strings.Join(r[1:], " "))
	}
	for _, m := range moves {
		code = append(code, strings.Join([]string{phaseNames[m.from], eventNames[m.on], guardNames[m.when], phaseNames[m.to], markNames[m.mark]}, " "))
	}
	slices.Sort(model)
	slices.Sort(code)
	if !slices.Equal(model, code) || len(slices.Compact(slices.Clone(code))) != len(code) {
		t.Fatalf("the moves of phases.go and of Runner.tla differ.\nphases.go:\n%s\nRunner.tla:\n%s", strings.Join(code, "\n"), strings.Join(model, "\n"))
	}
}

// runState is what the walk knows of a run: the phase, the program, and what
// the result says so far.
type runState struct {
	at                       phase
	o                        policy
	exited, ended            bool
	cause                    event // signalled or cancelled, once ctx has ended
	endedAfterExit, timedOut bool
	signal                   event // the event that set Result.Signal, or exited for none
	visited                  uint16
}

func (s runState) saw(p phase) bool { return s.visited&(1<<p) != 0 }

// allowed reports whether e can happen in s, as Allowed of Runner.tla says.
func allowed(s runState, e event) bool {
	switch e {
	case exited:
		return !s.exited
	case signalled, cancelled:
		return !s.ended
	case expired:
		return s.o.limited && !s.exited && !s.ended
	}
	return true
}

// eventsOf returns the events that Run waits for in phase p.
func eventsOf(p phase) []event {
	var out []event
	for _, m := range moves {
		if m.from == p && !slices.Contains(out, m.on) {
			out = append(out, m.on)
		}
	}
	return out
}

// take applies the move of next to s, as Take of Runner.tla does.
func take(s runState, e event) (runState, move) {
	m := next(s.at, e, s.o)
	s.at, s.visited = m.to, s.visited|1<<m.to
	s.exited = s.exited || e == exited || e == cleaned || e == killed
	if e == signalled || e == cancelled {
		s.endedAfterExit = s.endedAfterExit || s.exited
		s.ended, s.cause = true, e
	}
	switch m.mark {
	case stops:
		s.signal = e
	case timesOut:
		s.timedOut = true
	}
	return s, m
}

// rules are the invariants of Runner.tla, in the words of its comments.
var rules = []struct {
	name string
	hold func(runState) bool
}{
	{"a program at its limit gets SIGKILL at once", func(s runState) bool { return !s.timedOut || !s.saw(stopping) }},
	{"a result reports a timeout or a signal, never both", func(s runState) bool { return !s.timedOut || s.signal == exited }},
	{"a stop gives Cleanup to any program but a completion list", func(s runState) bool {
		return s.signal == exited || s.o.completion || s.saw(stopping) && !s.saw(killing)
	}},
	{"a stop kills a completion list at once", func(s runState) bool {
		return s.signal == exited || !s.o.completion || s.saw(killing) && !s.saw(stopping)
	}},
	{"a deadline or a cancel after the exit keeps the result (#188)", func(s runState) bool {
		return !s.endedAfterExit || s.cause != cancelled || s.signal == exited
	}},
	{"a Ctrl-C within the settle wait stops the program", func(s runState) bool {
		return !s.endedAfterExit || s.cause != signalled || s.signal == signalled
	}},
	{"the result names the signal that ended ctx", func(s runState) bool { return s.signal == exited || s.signal == s.cause }},
	{"only a completion list with a limit and no stop reads to its limit", func(s runState) bool {
		return !s.saw(reading) || s.o.completion && s.o.limited && s.signal == exited
	}},
	{"the runner reads to the deadline and returns only after the exit", func(s runState) bool {
		return !slices.Contains([]phase{draining, reading, done}, s.at) || s.exited
	}},
}

// walk visits every state that a run reaches from its start, for each
// program. It calls visit for each move, with the events that led to it.
func walk(visit func(path []event, from runState, m move, to runState)) {
	type item struct {
		s    runState
		path []event
	}
	var queue []item
	for _, o := range policies {
		queue = append(queue, item{runState{at: running, o: o, signal: exited, visited: 1 << running}, nil})
	}
	seen := map[runState]bool{}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if seen[it.s] {
			continue
		}
		seen[it.s] = true
		for _, e := range eventsOf(it.s.at) {
			if !allowed(it.s, e) {
				continue
			}
			to, m := take(it.s, e)
			path := append(slices.Clip(it.path), e)
			visit(path, it.s, m, to)
			queue = append(queue, item{to, path})
		}
	}
}

// TestEveryMoveKeepsTheRulesOfARun walks the table from the start of each
// program. It proves these facts:
//
//   - For each phase and event, exactly one guard holds for each program
//   - Each state keeps each rule of Runner.tla
//   - The walk takes each move
func TestEveryMoveKeepsTheRulesOfARun(t *testing.T) {
	for p := running; p < done; p++ {
		for _, e := range eventsOf(p) {
			for _, o := range policies {
				n := 0
				for _, m := range moves {
					if m.from == p && m.on == e && m.when.holds(o) {
						n++
					}
				}
				if n != 1 {
					t.Errorf("%d moves of %s on %s hold for %+v, want 1", n, phaseNames[p], eventNames[e], o)
				}
			}
		}
	}
	taken := map[move]bool{}
	walk(func(path []event, _ runState, m move, to runState) {
		taken[m] = true
		for _, r := range rules {
			if !r.hold(to) {
				t.Errorf("%s breaks after %v for %+v", r.name, names(path), to.o)
			}
		}
	})
	for _, m := range moves {
		if !taken[m] {
			t.Errorf("no run takes the move %s on %s for %s", phaseNames[m.from], eventNames[m.on], guardNames[m.when])
		}
	}
}

func names(path []event) []string {
	var out []string
	for _, e := range path {
		out = append(out, eventNames[e])
	}
	return out
}
