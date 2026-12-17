package status

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/finish"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/review"
	"github.com/pascalandy/nicely/tools/cmd/distill/state"
)

func (s Scope) Write(dir string, out io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	data, err := root.ReadFile("progress.toml")
	var p records.Progress
	if err == nil {
		var ds []records.Diagnostic
		p, ds = records.DecodeProgress("progress.toml", data)
		if len(ds) == 0 {
			_, ds = s.Frozen.Check(p, 0)
		}
		if len(ds) > 0 {
			return fmt.Errorf("correct progress.toml: %v", ds[0])
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if s.Workspace == nil {
		return json.NewEncoder(out).Encode(s.summarize(p, nil))
	}
	owned, err := os.OpenRoot(s.Workspace.Dir())
	if err != nil {
		return err
	}
	defer func() { _ = owned.Close() }()
	r := s.summarize(p, s.proven(owned))
	if err := s.verdict(owned, &r); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(r)
}

// Credit every required assertion separately. A stale receipt for one job cannot substitute for another.
func (s Scope) proven(root *os.Root) map[string]bool {
	pin, err := root.ReadFile("live-report.sha256")
	if err != nil || len(pin) != 64 || len(bytes.Trim(pin, "0123456789abcdef")) != 0 {
		return nil
	}
	raw, err := root.ReadFile("evidence/live/" + string(pin) + ".json")
	var report live.Report
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != string(pin) || json.Unmarshal(raw, &report) != nil || !report.Clean || len(report.Missing) > 0 {
		return nil
	}
	receipts := map[string]live.Receipt{}
	for _, r := range report.Receipts {
		key := r.Job + "/" + r.Assertion
		if _, duplicate := receipts[key]; duplicate {
			return nil
		}
		receipts[key] = r
	}
	passed := map[string]bool{}
	for _, c := range s.Plan.Cases {
		for _, a := range c.Assertions {
			key := a.Job + "/" + a.ID
			r, ok := receipts[key]
			passed[key] = ok && !c.Skip && r.Revision == s.Plan.Build.Revision && live.Resolve(s.Workspace, s.Binding, s.Plan, a, r) == nil
			delete(receipts, key)
		}
	}
	if len(receipts) != 0 {
		return nil
	}
	return credit(s.Binding.Required, s.Plan.Cases, passed)
}

// credit proves a job when each approved assertion and each assertion that the plan adds to it passed.
// An added assertion with a lost receipt cannot hide behind the approved ones.
func credit(required map[string][]string, cases []live.Case, passed map[string]bool) map[string]bool {
	failed := map[string]bool{}
	for _, c := range cases {
		for _, a := range c.Assertions {
			if !passed[a.Job+"/"+a.ID] {
				failed[a.Job] = true
			}
		}
	}
	proven := map[string]bool{}
	for job, ids := range required {
		proven[job] = !failed[job] && !slices.ContainsFunc(ids, func(id string) bool { return !passed[job+"/"+id] })
	}
	return proven
}

func (s Scope) verdict(root *os.Root, r *Report) error {
	if _, err := root.Lstat("review.jsonl"); errors.Is(err, os.ErrNotExist) && r.Next != nil {
		if _, err := root.Lstat("review.head"); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	b := review.Binding{Attempt: s.Binding.Attempt, SelectionSHA256: s.Binding.SelectionSHA256, Repository: s.Binding.Repository}
	checks, err := review.Check(s.Workspace, b, nil)
	// History validation precedes the checkout check. A dirty checkout cannot grant approval but must retain the round count.
	if err != nil {
		switch err.Error() {
		case "review requires a local Git checkout and commit", "dirty or unverifiable checkout. Commit all edits before review":
		default:
			return err
		}
	}
	log, readErr := root.ReadFile("review.jsonl")
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return fmt.Errorf("restore review.jsonl")
	}
	var last review.Event
	var authorized string
	for line := range bytes.Lines(log) {
		var event review.Event
		if err := json.Unmarshal(line, &event); err != nil {
			return err
		}
		if event.Review != nil {
			last, authorized = event, ""
		} else if event.Extension != nil {
			authorized = event.Revision
		}
	}
	r.ReviewRound = last.Round
	if err == nil && checks.Rounds != r.ReviewRound {
		return fmt.Errorf("review history changed, repeat status")
	}
	if last.Review != nil {
		for key, f := range last.Review.Findings {
			if strings.TrimSpace(f.Resolution) == "" {
				r.Findings = append(r.Findings, key)
			}
		}
		slices.Sort(r.Findings)
	}
	r.choose(last, checks, authorized, err, func() error { return finish.Check(s.Workspace, s.Binding, s.Plan, s.Frozen) })
	return nil
}

func (r *Report) choose(last review.Event, checks review.Result, authorized string, err error, verify func() error) {
	switch {
	case !state.CanReview(last.Round, last.Round+1) && checks.ApprovedRevision == "":
		r.Phase, r.Next, r.Sources = "stopped", &action{Action: "stop"}, []string{}
	case r.Next != nil:
	case err == nil && checks.ExtensionFor != 0 && authorized != checks.Revision:
		r.Phase, r.Next = "blocked", &action{Action: "restore-authorized-revision"}
		r.Blocked = append(r.Blocked, block{"", "stale-extension", "coordinator", "Restore revision " + authorized + " before assigning a reviewer."})
	case len(r.Findings) > 0 && (err != nil || last.Revision == checks.Revision):
		r.Phase, r.Next = "reviewing", &action{Action: "resolve-findings"}
	default:
		failure := verify()
		switch {
		case failure == nil:
			r.Phase, r.Ready = "ready", true
		case err != nil || failure.Error() != checks.Diagnostic:
			r.Phase, r.Next = "verifying", &action{Action: "check-verification"}
			r.Blocked = append(r.Blocked, block{"", "verification", "agent", "Run distill finish and correct the reported prerequisite."})
		case !state.CanReview(last.Round, checks.ExtensionFor):
			r.Phase, r.Next = "blocked", &action{Action: "authorize-review"}
			r.Blocked = append(r.Blocked, block{"", "review-limit", "coordinator", "Authorize another review round."})
		default:
			r.Phase, r.Next = "blocked", &action{Action: "assign-reviewer"}
			r.Blocked = append(r.Blocked, block{"", "missing-reviewer", "coordinator", "Assign a fresh independent reviewer."})
		}
	}
}
