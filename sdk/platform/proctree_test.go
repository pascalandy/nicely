package platform

import (
	"os"
	"slices"
	"testing"
)

func TestTreeRetainsVerifiedOrphansAndRejectsReusedPIDs(t *testing.T) {
	tree := Track(10)

	initial := []process{
		{pid: 1, ppid: 0, start: processStart{sec: 1, sub: 1}},
		{pid: 10, ppid: 1, start: processStart{sec: 10, sub: 1}},
		{pid: 20, ppid: 10, start: processStart{sec: 20, sub: 1}},
		{pid: 30, ppid: 20, start: processStart{sec: 30, sub: 1}},
		{pid: 40, ppid: 30, start: processStart{sec: 40, sub: 1}},
		{pid: 99, ppid: 1, start: processStart{sec: 99, sub: 1}},
	}
	if got := tree.liveFrom(initial); !slices.Equal(got, []int{20, 30, 40}) {
		t.Fatalf("initial live = %v, want [20 30 40]", got)
	}

	// Simulate macOS reparenting: 20 and 30 exit, 40 is reparented to PID 1
	// with its original start token and spawns child 50.
	reparented := []process{
		{pid: 1, ppid: 0, start: processStart{sec: 1, sub: 1}},
		{pid: 10, ppid: 1, start: processStart{sec: 10, sub: 1}},
		{pid: 20, ppid: 10, start: processStart{sec: 20, sub: 1}, zombie: true},
		{pid: 40, ppid: 1, start: processStart{sec: 40, sub: 1}},
		{pid: 50, ppid: 40, start: processStart{sec: 50, sub: 1}},
		{pid: 99, ppid: 1, start: processStart{sec: 99, sub: 1}},
	}
	if got := tree.liveFrom(reparented); !slices.Equal(got, []int{40, 50}) {
		t.Fatalf("reparented live = %v, want [40 50]", got)
	}

	// Simulate PID reuse: 40 exits and an unrelated process reuses PID 40
	// with a different start token while 50 stays alive under PID 1.
	reused := []process{
		{pid: 1, ppid: 0, start: processStart{sec: 1, sub: 1}},
		{pid: 10, ppid: 1, start: processStart{sec: 10, sub: 1}},
		{pid: 40, ppid: 1, start: processStart{sec: 40, sub: 2}},
		{pid: 50, ppid: 1, start: processStart{sec: 50, sub: 1}},
	}
	if got := tree.liveFrom(reused); !slices.Equal(got, []int{50}) {
		t.Fatalf("reused live = %v, want [50]", got)
	}

	// Once 50 becomes a zombie, no owned process remains live.
	finished := []process{
		{pid: 1, ppid: 0, start: processStart{sec: 1, sub: 1}},
		{pid: 10, ppid: 1, start: processStart{sec: 10, sub: 1}},
		{pid: 40, ppid: 1, start: processStart{sec: 40, sub: 2}},
		{pid: 50, ppid: 1, start: processStart{sec: 50, sub: 1}, zombie: true},
	}
	if got := tree.liveFrom(finished); len(got) != 0 {
		t.Fatalf("finished live = %v, want empty", got)
	}
}

func TestProcessesReportsStartTokenForSelf(t *testing.T) {
	table, err := processes()
	if err != nil {
		t.Fatal(err)
	}
	self := os.Getpid()
	idx := slices.IndexFunc(table, func(p process) bool { return p.pid == self })
	if idx < 0 {
		t.Fatalf("self PID %d missing from process table", self)
	}
	if table[idx].start == (processStart{}) {
		t.Fatalf("self PID %d has zero start token", self)
	}
}
