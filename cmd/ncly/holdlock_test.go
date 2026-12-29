package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

// holdLock holds a lock file as another ncly would, so a scenario proves
// what a command does meanwhile: holdlock <lock> <ready> [shared]. It
// takes the lock with flock, as sdk/platform does: exclusive as an
// execution, or shared as a probe with shared. It writes the file ready
// once it holds the lock, then waits until a signal ends it, which
// releases the lock. It ends on its own after a minute, so a failed
// scenario leaves nothing running.
func holdLock() {
	n := len(os.Args)
	if n != 3 && (n != 4 || os.Args[3] != "shared") {
		fmt.Fprintln(os.Stderr, "usage: holdlock <lock> <ready> [shared]")
		os.Exit(2)
	}
	how := unix.LOCK_EX
	if n == 4 {
		how = unix.LOCK_SH
	}
	f, err := os.OpenFile(os.Args[1], os.O_RDWR|os.O_CREATE, 0o600)
	if err == nil {
		err = unix.Flock(int(f.Fd()), how)
	}
	if err == nil {
		err = os.WriteFile(os.Args[2], nil, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "holdlock:", err)
		os.Exit(1)
	}
	time.Sleep(time.Minute)
	// The file must stay open while the scenario expects the lock to be held.
	runtime.KeepAlive(f)
}
