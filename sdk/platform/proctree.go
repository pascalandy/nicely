// Package platform holds what ncly needs from the operating system: the
// process tree that cleanup reaches, as Programs that ncly runs in
// contract.md defines, and the durable writes and the locks of the files
// in the state folder, as Record format defines.
package platform

import "slices"

// processStart identifies one kernel process incarnation across PID reuse.
// Linux stores /proc/<pid>/stat field 22 in sub.
// Darwin stores P_starttime seconds in sec and microseconds in sub.
type processStart struct {
	sec, sub int64
}

// process is one entry of the process table.
type process struct {
	pid, ppid int
	start     processStart
	zombie    bool
}

// Descendants returns the running processes whose chain of parents leads
// to pid, found through their parent process, so a descendant that left
// the process group of its parent is still found.
func Descendants(pid int) []int {
	table, err := processes()
	if err != nil {
		return nil
	}
	return descendantsFrom(pid, table)
}

func descendantsFrom(root int, table []process) []int {
	children := make(map[int][]process, len(table))
	for _, p := range table {
		children[p.ppid] = append(children[p.ppid], p)
	}
	var found []int
	visited := map[int]bool{root: true}
	queue := []int{root}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]
		for _, child := range children[parent] {
			if visited[child.pid] {
				continue
			}
			visited[child.pid] = true
			queue = append(queue, child.pid)
			if !child.zombie {
				found = append(found, child.pid)
			}
		}
	}
	return found
}

// Tree tracks descendants of root by verified (pid, start) identity.
// An observed child reparented on macOS stays tracked during cleanup.
// A reused PID with a different start token is never signaled.
type Tree struct {
	root int
	seen map[int]processStart
}

// Track begins tracking descendants of root.
func Track(root int) *Tree { return &Tree{root: root, seen: map[int]processStart{}} }

// Live refreshes the process table and records new descendants of root.
// It drops exited processes and reused PIDs.
// It returns live owned PIDs in parent-before-child order.
func (t *Tree) Live() []int {
	table, err := processes()
	if err != nil {
		return nil
	}
	return t.liveFrom(table)
}

func (t *Tree) liveFrom(table []process) []int {
	byPID := make(map[int]process, len(table))
	children := make(map[int][]process, len(table))
	for _, p := range table {
		byPID[p.pid] = p
		children[p.ppid] = append(children[p.ppid], p)
	}
	var found []int
	visited := map[int]bool{t.root: true}
	walk := func(startPID int) {
		queue := []int{startPID}
		for len(queue) > 0 {
			parent := queue[0]
			queue = queue[1:]
			for _, child := range children[parent] {
				if visited[child.pid] {
					continue
				}
				visited[child.pid] = true
				queue = append(queue, child.pid)
				if !child.zombie {
					t.seen[child.pid] = child.start
					found = append(found, child.pid)
				}
			}
		}
	}
	walk(t.root)
	orphans := map[int]bool{}
	var orphanPIDs []int
	for pid, start := range t.seen {
		p, ok := byPID[pid]
		if !ok || p.zombie || p.start != start {
			delete(t.seen, pid)
			continue
		}
		if !visited[pid] {
			orphans[pid] = true
			orphanPIDs = append(orphanPIDs, pid)
		}
	}
	slices.Sort(orphanPIDs)
	for _, pass := range []bool{true, false} {
		for _, pid := range orphanPIDs {
			if visited[pid] || (pass && orphans[byPID[pid].ppid]) {
				continue
			}
			visited[pid] = true
			found = append(found, pid)
			walk(pid)
		}
	}
	return found
}

// Running reports whether a process runs. A zombie, which has exited and
// waits for its parent to read its status, no longer runs.
func Running(pid int) bool {
	table, err := processes()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(table, func(p process) bool { return p.pid == pid && !p.zombie })
}
