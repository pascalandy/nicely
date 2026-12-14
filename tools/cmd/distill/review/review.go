// Package review replays the independent verdicts and extensions of one distillation attempt.
package review

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/state"
)

// Binding comes from LoadAttempt and the local checkout.
type Binding struct{ Attempt, SelectionSHA256, Repository string }

// The trusted caller identifies sessions. The first round pins the author and coordinator.
// An event has either a review or a prior extension, never both.
type Event struct {
	Attempt, SelectionSHA256, Revision string
	Author, Coordinator, Session       string
	Round                              int
	Review                             *Diff
	Extension                          *Extension
}

// Scope is full for the original request. Follow-up covers open findings, corrections and their effects.
type Diff struct {
	Scope, Verdict, TestedRevision string
	Checks                         map[string]string
	Findings                       map[string]Finding
}

// Findings are keyed by description. Repeat each open finding until a reviewer records its resolution.
type Finding struct{ Kind, Resolution string }

// Identify an open finding or the previously reviewed commit that this revision corrects.
type Extension struct{ Finding, CorrectionOf, Reason string }

type Result struct {
	Revision, ApprovedRevision, Diagnostic string
	Rounds, ExtensionFor                   int
}

type history struct {
	Result
	last       Event
	authorized string
	seen       map[string]bool
}

var (
	session  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_./:-]*$`)
	revision = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

func (h *history) apply(b Binding, e Event) error {
	if e.Attempt != b.Attempt || e.SelectionSHA256 != b.SelectionSHA256 || !revision.MatchString(e.Revision) || e.Round != h.Rounds+1 {
		return fmt.Errorf("bind the next round to this attempt, approved selection and full revision")
	}
	if !session.MatchString(e.Author) || !session.MatchString(e.Coordinator) || e.Author == e.Coordinator || !session.MatchString(e.Session) ||
		h.Rounds > 0 && (e.Author != h.last.Author || e.Coordinator != h.last.Coordinator) {
		return fmt.Errorf("name distinct stable author and coordinator sessions and the acting session")
	}
	if x := e.Extension; x != nil {
		if e.Review != nil || e.Session != e.Coordinator || state.CanReview(h.Rounds, h.ExtensionFor) || !state.CanReview(h.Rounds, e.Round) {
			return fmt.Errorf("only the coordinator may separately authorize round four or five once")
		}
		finding, ok := h.last.Review.Findings[x.Finding]
		documented := ok && strings.TrimSpace(finding.Resolution) == "" && x.CorrectionOf == ""
		correction := x.Finding == "" && x.CorrectionOf == h.last.Revision && e.Revision != h.last.Revision
		if strings.TrimSpace(x.Reason) == "" || !documented && !correction {
			return fmt.Errorf("justify extension with an open finding or a correction of the last reviewed revision")
		}
		h.ExtensionFor, h.authorized = e.Round, e.Revision
		return nil
	}
	if !state.CanReview(h.Rounds, h.ExtensionFor) || h.authorized != "" && h.authorized != e.Revision {
		return fmt.Errorf("review budget exhausted or missing prior extension for this revision")
	}
	if e.Session == e.Author || e.Session == e.Coordinator || h.seen[e.Session] {
		return fmt.Errorf("choose a fresh independent reviewer session")
	}
	d := e.Review
	if d == nil || d.TestedRevision != e.Revision || d.Findings == nil || d.Verdict != "approve" && d.Verdict != "reject" {
		return fmt.Errorf("record findings, tested revision and independent approve or reject verdict")
	}
	scope := "full"
	if h.Rounds > 0 {
		scope = "follow-up"
		for id, f := range h.last.Review.Findings {
			if strings.TrimSpace(f.Resolution) == "" && d.Findings[id].Kind != f.Kind {
				return fmt.Errorf("include each open finding and document its resolution")
			}
		}
	}
	if d.Scope != scope {
		return fmt.Errorf("review scope must be %s", scope)
	}
	h.Diagnostic = ""
	if d.Verdict == "reject" {
		h.Diagnostic = "Diff rejected. Resolve findings and request another review"
	}
	checks := []string{"describe", "doctor", "dry-run", "check", "live"}
	for _, name := range checks {
		switch d.Checks[name] {
		case "pass":
		case "fail":
			h.Diagnostic = name + " failed. Repeat execution checks and review"
		default:
			return fmt.Errorf("record pass or fail for %s", name)
		}
	}
	if len(d.Checks) != len(checks) {
		return fmt.Errorf("unknown execution check")
	}
	for id, f := range d.Findings {
		if strings.TrimSpace(id) == "" || f.Kind != "blocker" && f.Kind != "should" && f.Kind != "hit" {
			return fmt.Errorf("describe each blocker, should or review hit")
		}
		if strings.TrimSpace(f.Resolution) == "" {
			h.Diagnostic = "Open blocker, should or unexplained hit. Resolve and request another review"
		}
	}
	h.seen[e.Session] = true
	h.last, h.Rounds, h.ExtensionFor, h.authorized = e, e.Round, 0, ""
	return nil
}
