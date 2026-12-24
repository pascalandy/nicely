package runner

import "time"

// signalSettle is how long Run waits, once the program has exited, for a
// signal that ncly received at the same time, which the Go runtime delivers
// within a millisecond. A signal that arrives later changes nothing.
const signalSettle = 25 * time.Millisecond
