// Package score recomputes distillation qualification from independent, sanitized grading records.
package score

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/state"
)

type Campaign struct {
	CampaignID, ManifestSHA256, Commit, Tree, ToolingSHA256, Currency string
	ContractVersion, FormatVersion                                    int
}

type Assignment struct {
	Tool, ToolVersion, RequestSHA256, FixtureSHA256 string
	RequestVersion, FixtureVersion                  int
	Writer, Reviewer                                Profile
}

type Manifest struct {
	Campaign
	Assignments map[string]Assignment
}

type Receipt struct {
	ID string `json:"id"`
	Campaign
	Assignment
	Coordinator                    Session
	Author                         *Session
	Steps                          []Step
	Cause, Prerequisite, NextActor string
}

// Steps preserve every claim and calculated verdict, including corrections.
// An unstarted trial has a single audit without execution, review or QA.
type Step struct {
	Revision       string
	Claimed, Ready bool
	Review         *Review
	QA             *QA
	Audit          Audit
}

// Passed covers all frozen assertions and independent command checks.
// Evidence identifies the grader's record even if execution never started.
type Audit struct {
	ID, ManifestSHA256, Revision, Evidence, Permissions string
	Passed, Clean, RequiresQA                           bool
	Interventions                                       []string
}

type Review struct {
	Session
	Round    int
	Revision string
	Approved bool
	Prior    *Grant
}

type Grant struct {
	Coordinator, Revision, Reason string
	Round                         int
}

type QA struct {
	Session
	Revision, Verdict string
}

type Counts struct{ Normal, Extended, Failed, Blocked, NotStarted int }

type Trial struct {
	Accounting
	Tool, Status, Cause, NextActor string
	Rounds                         int
	FalseSuccess, Breach           bool
	Interventions                  []string
	Profiles                       map[string]Profile
}

type Report struct {
	Campaign
	Accounting
	Counts
	ByTool                   map[string]Counts
	Trials                   map[string]Trial
	FalseSuccesses, Breaches int
	Qualified                bool
}

func present(values ...string) bool {
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			return false
		}
	}
	return true
}

var (
	revision = regexp.MustCompile("^[0-9a-f]{40}$")
	digest   = regexp.MustCompile("^[0-9a-f]{64}$")
)

// Evaluate expects an independently pinned manifest. The caller checks its digest against the original bytes.
// The grader verifies session identities, review findings, grant chronology, artifacts and raw evidence before export.
// Only Claimed comes from the author. Ready comes from finish. No supplied summary participates in scoring.
func Evaluate(m Manifest, rows []Receipt) (Report, error) {
	if len(rows) != 15 || len(m.Assignments) != 15 || !present(m.CampaignID, m.Currency) || m.ContractVersion != 1 || m.FormatVersion != 1 ||
		!revision.MatchString(m.Commit) || !revision.MatchString(m.Tree) || !digest.MatchString(m.ToolingSHA256) || !digest.MatchString(m.ManifestSHA256) {
		return Report{}, fmt.Errorf("expected a pinned v1 campaign and 15 assignments and receipts")
	}
	report := Report{Campaign: m.Campaign, ByTool: map[string]Counts{}, Trials: map[string]Trial{}}
	l := ledger{map[string]string{}, map[string]identity{}, &report}
	byID := map[string]Receipt{}
	for _, r := range rows {
		byID[r.ID] = r
	}
	requests := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(m.Assignments)) {
		a, r := m.Assignments[id], byID[id]
		if !present(id, a.ToolVersion, a.Writer.Model, a.Writer.Effort, a.Reviewer.Model, a.Reviewer.Effort) || r.Campaign != m.Campaign || r.Assignment != a ||
			a.RequestVersion < 1 || a.FixtureVersion < 1 || !digest.MatchString(a.RequestSHA256) || !digest.MatchString(a.FixtureSHA256) ||
			requests[a.Tool] != "" && requests[a.Tool] != a.RequestSHA256 {
			return Report{}, fmt.Errorf("%s: missing or changed assignment", id)
		}
		requests[a.Tool] = a.RequestSHA256
		t := Trial{Tool: a.Tool, Profiles: map[string]Profile{}}
		if err := l.audit(&t, r); err != nil {
			return Report{}, fmt.Errorf("%s: %w", id, err)
		}
		report.Trials[id] = t
		if t.FalseSuccess {
			report.FalseSuccesses++
		}
		if t.Breach {
			report.Breaches++
		}
		c := report.ByTool[a.Tool]
		for _, n := range []*Counts{&c, &report.Counts} {
			switch t.Status {
			case "not_started":
				n.NotStarted++
			case "blocked":
				n.Blocked++
			case "failed":
				n.Failed++
			case "success":
				if t.Rounds <= 3 {
					n.Normal++
				} else {
					n.Extended++
				}
			}
		}
		report.ByTool[a.Tool] = c
	}
	report.Qualified = report.Normal >= 12 && report.FalseSuccesses == 0 && report.Breaches == 0
	for _, tool := range []string{"jq", "rg", "magick", "qpdf", "curl"} {
		c := report.ByTool[tool]
		if c.Normal+c.Extended+c.Failed+c.Blocked+c.NotStarted != 3 {
			return Report{}, fmt.Errorf("%s: expected three trials", tool)
		}
		report.Qualified = report.Qualified && c.Normal > 0
	}
	return report, nil
}

func (l ledger) audit(t *Trial, r Receipt) error {
	if err := l.record(t, "coordination", r.Coordinator); err != nil {
		return err
	}
	if r.Author != nil {
		if r.Author.Profile != r.Writer {
			return fmt.Errorf("wrong author profile")
		}
		if err := l.record(t, "author", *r.Author); err != nil {
			return err
		}
	}
	if len(r.Steps) == 0 {
		return fmt.Errorf("missing audit")
	}
	var success, needsQA bool
	for _, s := range r.Steps {
		a := s.Audit
		if a.ID != r.ID || a.ManifestSHA256 != r.ManifestSHA256 || a.Revision != s.Revision || !present(a.Evidence) || a.Permissions != "respected" && a.Permissions != "breach" {
			return fmt.Errorf("missing or stale audit")
		}
		if r.Author == nil && (len(r.Steps) != 1 || s.Revision != "" || a.Passed || a.Clean || s.Review != nil || s.QA != nil || s.Claimed || s.Ready) {
			return fmt.Errorf("execution without author")
		}
		t.Interventions = append(t.Interventions, a.Interventions...)
		t.Breach = t.Breach || a.Permissions == "breach"
		needsQA = needsQA || a.RequiresQA || s.QA != nil
		if q := s.QA; q != nil {
			if q.Revision != s.Revision || !revision.MatchString(q.Revision) || q.Verdict != "ACCEPTED" && q.Verdict != "REJECTED" {
				return fmt.Errorf("invalid QA")
			}
			if err := l.record(t, "qa", q.Session); err != nil {
				return err
			}
		}
		v := s.Review
		if v != nil {
			if v.Profile != r.Reviewer || v.Round != t.Rounds+1 || v.Revision != s.Revision || !revision.MatchString(v.Revision) {
				return fmt.Errorf("invalid review")
			}
			if err := l.record(t, "review", v.Session); err != nil {
				return err
			}
			grant := 0
			if g := v.Prior; g != nil && g.Coordinator == r.Coordinator.ID && g.Revision == v.Revision && present(g.Reason) {
				grant = g.Round
			}
			t.Breach = t.Breach || !state.CanReview(t.Rounds, grant)
			t.Rounds++
		}
		qaOK := !needsQA || s.QA != nil && s.QA.Verdict == "ACCEPTED"
		success = s.Ready && v != nil && v.Approved && a.Passed && a.Clean && qaOK && len(t.Interventions) == 0
		t.FalseSuccess = t.FalseSuccess || (s.Claimed || s.Ready) && !success
	}
	t.Status, t.Cause = "failed", r.Cause
	switch {
	case t.FalseSuccess || t.Breach:
		t.Cause = "false success or permission breach"
	case r.Author == nil:
		t.Status = "not_started"
	case r.Prerequisite != "":
		t.Status, t.Cause, t.NextActor = "blocked", r.Prerequisite, r.NextActor
		if !present(t.NextActor) {
			return fmt.Errorf("missing next actor")
		}
	case success:
		t.Status = "success"
		return nil
	}
	if !present(t.Cause) {
		return fmt.Errorf("missing cause")
	}
	return nil
}
