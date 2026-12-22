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

	"github.com/pascalandy/nicely/tools/cmd/distill/finish"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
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
	r.choose(func() error { return finish.Check(s.Workspace, s.Binding, s.Plan, s.Frozen) })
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

func (r *Report) choose(verify func() error) {
	if r.Next != nil {
		return
	}
	if err := verify(); err != nil {
		r.Phase, r.Next = "verifying", &action{Action: "run-verify"}
		r.Blocked = append(r.Blocked, block{"", "verification", "agent", "Run just distill verify and correct the reported prerequisite."})
		return
	}
	r.Phase, r.Ready = "ready", true
}
