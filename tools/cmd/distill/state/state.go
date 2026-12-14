// Package state applies validated job events and derives the next phase of an official provider attempt.
package state

import "fmt"

var moves = []struct{ from, on, to string }{
	{"new", "identify", "missing"},
	{"missing", "implement", "implemented"},
	{"implemented", "verify", "tested"},
	{"missing", "block", "blocked"},
	{"implemented", "block", "blocked"},
	{"tested", "block", "blocked"},
	{"blocked", "resume-absent", "missing"},
	{"blocked", "resume-present", "implemented"},
	{"tested", "invalidate", "implemented"},
	{"implemented", "remove", "missing"},
	{"missing", "exclude", "out-of-scope"},
	{"out-of-scope", "restore", "missing"},
}

// Move applies one event after the caller validates its evidence. Reapplying it at its destination has no effect.
func Move(from, event string) (string, error) {
	for _, m := range moves {
		if m.on == event && (from == m.from || from == m.to) {
			return m.to, nil
		}
	}
	return from, fmt.Errorf("cannot apply %q to job in state %q", event, from)
}

const maxRounds = 5

// CanReview takes the completed round count and the round authorized by a validated extension, or zero.
func CanReview(rounds, extensionFor int) bool {
	return rounds >= 0 && rounds < maxRounds && (rounds < 3 || extensionFor == rounds+1)
}

// Attempt holds validated facts. Selected comes from the frozen decision, including prior waves.
// Evidence maps each currently tested job with complete live proof to the attempt that supplied it.
type Attempt struct {
	ID, Revision, ApprovedRevision          string
	Selected                                []string
	Evidence                                map[string]string
	Rounds                                  int
	Intake, Inventory, Started, Implemented bool
	Verified                                bool // Client, refusals, registration, execution checks and cleanup passed.
	Blocked                                 bool // No independent work remains.
	Stopped                                 bool
}

func (a Attempt) Phase() string {
	approved := a.Rounds > 0 && a.Revision != "" && a.ApprovedRevision == a.Revision
	switch {
	case a.Stopped || a.Rounds < 0 || a.Rounds > maxRounds || a.Rounds == maxRounds && !approved:
		return "stopped"
	case a.Blocked:
		return "blocked"
	case a.ID == "" || a.Revision == "" || !a.Intake:
		return "intake"
	case !a.Inventory || len(a.Selected) == 0:
		return "inventory"
	case !a.Started:
		return "scoped"
	case !a.Implemented:
		return "implementing"
	case !a.Verified:
		return "verifying"
	}
	for _, job := range a.Selected {
		if a.Evidence[job] != a.ID {
			return "verifying"
		}
	}
	if !approved {
		return "reviewing"
	}
	return "ready"
}
