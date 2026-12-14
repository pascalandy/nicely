// Package status chooses one local action from the frozen request and verified evidence.
package status

import (
	"cmp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/access"
	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
	"github.com/pascalandy/nicely/tools/cmd/distill/selection"
	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

// Scope comes from the pinned provider files or an owned attempt. Only the latter can earn live credit.
type Scope struct {
	Inventory inventory.Inventory
	Selection records.Selection
	Frozen    *selection.Frozen
	Grants    access.Grants
	Workspace *workspace.Workspace
	Binding   live.Binding
	Plan      live.Plan
}

type action struct {
	Job    string `json:"job,omitempty"`
	Action string `json:"action"`
}

type block struct {
	Job      string `json:"job,omitempty"`
	Obstacle string `json:"obstacle"`
	Actor    string `json:"actor"`
	Fix      string `json:"fix"`
}

type Report struct {
	Tool         string              `json:"tool"`
	Executable   string              `json:"executable"`
	Request      string              `json:"request"`
	Selected     []string            `json:"selected"`
	Grants       access.Grants       `json:"grants"`
	Wave         int                 `json:"wave"`
	Phase        string              `json:"phase"`
	Expected     int                 `json:"expected"`
	Tested       int                 `json:"tested"`
	Missing      []string            `json:"missing"`
	Blocked      []block             `json:"blocked"`
	ReviewRound  int                 `json:"review_round"`
	Ready        bool                `json:"ready"`
	Next         *action             `json:"next"`
	Sources      []string            `json:"sources"`
	Counts       map[string]int      `json:"counts"`
	Exclusions   []map[string]string `json:"exclusions"`
	Findings     []string            `json:"findings"`
	HumanActions []block             `json:"human_actions"`
}

// Describe the prerequisite without copying tool errors, private paths or credentials.
func obstacle(row records.Job) block {
	cause, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(row.LastFailure)), " ")
	switch strings.TrimSuffix(cause, ":") {
	case "missing-key":
		return block{row.ID, "missing-key", "human", "Store the key and grant access to the provider."}
	case "sandbox-required":
		return block{row.ID, "sandbox-required", "human", "Supply a disposable sandbox."}
	case "missing-fixture":
		return block{row.ID, "missing-fixture", "fixture-owner", "Supply the required QA data in this workspace."}
	case "missing-access", "login-required":
		return block{row.ID, "missing-access", "human", "Complete the required access step."}
	}
	actor := "agent"
	switch row.Owner {
	case "human", "coordinator", "fixture-owner":
		actor = row.Owner
	}
	return block{row.ID, cmp.Or(row.Gap, "job-failure"), actor, "Resolve the prerequisite recorded in progress.toml and retry this job."}
}

func (s Scope) summarize(p records.Progress, proven map[string]bool) Report {
	inv := s.Inventory
	r := Report{
		Tool: inv.Tool.PublicName, Executable: inv.Tool.Executable, Request: s.Selection.Request, Grants: s.Grants,
		Missing: []string{}, Blocked: []block{}, Sources: []string{}, HumanActions: []block{}, Exclusions: []map[string]string{}, Findings: []string{},
	}
	waves := slices.Clone(s.Selection.Waves)
	slices.SortFunc(waves, func(a, b records.Wave) int { return cmp.Compare(a.ID, b.ID) })
	for _, w := range waves {
		r.Wave = w.ID
		r.Selected = append(r.Selected, w.Selected...)
	}
	r.Expected = len(r.Selected)
	deps := map[string][]string{}
	for _, j := range inv.Jobs {
		deps[j.ID] = j.DependsOn
		if j.Reason != "" {
			r.Exclusions = append(r.Exclusions, map[string]string{"job": j.ID, "reason": j.Reason})
		}
	}
	rows := map[string]records.Job{}
	for _, row := range p.Jobs {
		rows[row.ID] = row
	}
	pending := map[string]string{}
	for _, id := range r.Selected {
		row := rows[id]
		switch {
		case row.Status == "blocked":
			b := obstacle(row)
			r.Blocked = append(r.Blocked, b)
			if b.Actor == "human" {
				r.HumanActions = append(r.HumanActions, b)
			}
			pending[id] = "blocked"
		case row.Wave == 0 || row.Status == "missing":
			r.Missing = append(r.Missing, id)
			pending[id] = "restore-job"
			if row.Wave != 0 {
				pending[id] = "implement-job"
			}
		case row.Status == "tested" && row.ToolVersion == inv.Tool.Version && proven[id]:
			r.Tested++
		default:
			pending[id] = "verify-job"
		}
	}
	r.Counts = map[string]int{"missing": len(r.Missing), "blocked": len(r.Blocked), "out-of-scope": len(r.Exclusions), "tested": r.Tested, "implemented": len(pending) - len(r.Missing) - len(r.Blocked)}
	// Resolve dependencies before consumers, even through an unselected command.
	waiting := map[string]bool{}
	var waits func(string) bool
	waits = func(id string) bool {
		if known, ok := waiting[id]; ok {
			return known
		}
		waiting[id] = slices.ContainsFunc(deps[id], func(dep string) bool { return pending[dep] != "" || waits(dep) })
		return waiting[id]
	}
	for _, id := range r.Selected {
		a := pending[id]
		if a == "" || a == "blocked" || waits(id) {
			continue
		}
		r.Next = &action{id, a}
		r.Phase = "verifying"
		if a != "verify-job" {
			r.Phase = "implementing"
			if len(p.Jobs) == 0 {
				r.Phase = "scoped"
			}
		}
		break
	}
	for _, b := range r.Blocked {
		if r.Next != nil {
			break
		}
		if waits(b.Job) {
			continue
		}
		r.Phase, r.Next = "blocked", &action{b.Job, "unblock-job"}
		if b.Obstacle == "missing-key" {
			r.Next.Action = "grant-key"
		}
	}
	if r.Next != nil {
		for _, c := range inv.Coverage {
			if c.Job == r.Next.Job && !slices.Contains(r.Sources, c.SourceID) {
				r.Sources = append(r.Sources, c.SourceID)
			}
		}
	}
	return r
}
