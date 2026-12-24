package runner

import (
	"syscall"
	"time"
)

// signalSettle is how long Run waits, once the program has exited, for a
// signal that ncly received at the same time, which the Go runtime delivers
// within a millisecond. A signal that arrives later changes nothing.
const signalSettle = 25 * time.Millisecond

// lateSignalSettle replaces signalSettle when a program that shares the
// terminal exits as a signal ends it. The signal then very likely reached ncly
// too, and a loaded machine can hold ncly's copy back for longer than
// signalSettle.
const lateSignalSettle = 250 * time.Millisecond

// settleTime returns how long Run waits for a signal after p exited. Without
// the terminal, p runs in its own session, where no Ctrl-C reaches it.
func settleTime(p Program, exit int) time.Duration {
	if p.Terminal && (exit == 128+int(syscall.SIGINT) || exit == 128+int(syscall.SIGTERM)) {
		return lateSignalSettle
	}
	return signalSettle
}
