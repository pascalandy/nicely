package runner

import (
	"os"
	"syscall"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
)

// waitCleanup reserves a tail of the existing deadline for the direct program
// after forcing its descendants to stop. Both deadlines count from start.
func waitCleanup(tree *platform.Tree, exited <-chan struct{}, program int, start time.Time, reserve time.Duration) {
	stop := ForceStopAfter(start, Cleanup-reserve)
	if reserve > 0 {
		select {
		case <-exited:
			return
		case <-stop:
			signalTree(tree, syscall.SIGKILL, program)
		}
		stop = time.After(time.Until(start.Add(Cleanup)))
	}
	select {
	case <-exited:
	case <-stop:
		signalTree(tree, syscall.SIGKILL, 0)
		<-exited
	}
}

// stopDescendants waits until no observed or attached descendant runs, then
// sends SIGKILL to survivors at the force-stop deadline and waits briefly for exit.
func stopDescendants(tree *platform.Tree, start time.Time, wait time.Duration) {
	if len(tree.Live()) == 0 {
		return
	}
	stop := ForceStopAfter(start, wait)
	for len(tree.Live()) > 0 {
		select {
		case <-stop:
			signalTree(tree, syscall.SIGKILL, 0)
			reapEnds := time.Now().Add(time.Second)
			for len(tree.Live()) > 0 && time.Now().Before(reapEnds) {
				signalTree(tree, syscall.SIGKILL, 0)
				time.Sleep(20 * time.Millisecond)
			}
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// signalTree refreshes observed descendants and sends sig to every running
// descendant except keep, when nonzero. A parent gets it before its children:
// a parent that sees a child end first exits without its answer, or reports
// the kill on stderr. verification/runner/Tree.tla checks this order.
func signalTree(tree *platform.Tree, sig os.Signal, keep int) {
	for _, pid := range tree.Live() {
		if pid == keep {
			continue
		}
		if process, err := os.FindProcess(pid); err == nil {
			_ = process.Signal(sig)
			// On Linux, FindProcess opens a pidfd that only Release or the
			// garbage collector closes.
			_ = process.Release()
		}
	}
}
