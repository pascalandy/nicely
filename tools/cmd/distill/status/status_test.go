package status

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/review"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Simulate already validated evidence for the documented 66/67 example.
// The live runner currently supports only page counts and invalid PDF refusals.
func TestMissingInternalJob(t *testing.T) {
	const lost = "tuning-password-file"
	s := Scope{Inventory: inventory.Inventory{Tool: inventory.Tool{PublicName: "qpdf", Version: "12.4.2"}, Jobs: []inventory.Job{{ID: "help", Reason: "tool-upkeep"}, {ID: lost, Class: "internal"}}}}
	w := records.Wave{ID: 1}
	p := records.Progress{}
	proven := map[string]bool{}
	for i := range 66 {
		id := fmt.Sprintf("inspect-%d", i)
		w.Selected = append(w.Selected, id)
		p.Jobs = append(p.Jobs, records.Job{ID: id, Wave: 1, Status: "tested", ToolVersion: s.Inventory.Tool.Version})
		proven[id] = true
	}
	w.Selected = append(w.Selected, lost)
	s.Selection = records.Selection{Request: "all", Waves: []records.Wave{w}}
	p.Jobs = append(p.Jobs, records.Job{ID: lost, Class: "internal", Status: "missing", Use: "reader"})
	r := s.summarize(p, proven)
	if r.Tool != "qpdf" || r.Wave != 1 || r.Expected != 67 || r.Tested != 66 || r.Ready || r.Phase != "implementing" || !slices.Equal(r.Missing, []string{lost}) || r.Next == nil || *r.Next != (action{lost, "restore-job"}) {
		t.Fatalf("%+v", r)
	}
	if !maps.Equal(r.Counts, map[string]int{"implemented": 0, "tested": 66, "missing": 1, "out-of-scope": 1, "blocked": 0}) || len(r.Exclusions) != 1 || r.Exclusions[0]["reason"] != "tool-upkeep" {
		t.Fatal(r.Counts, r.Exclusions)
	}
}

func TestBlockedDependency(t *testing.T) {
	s := Scope{Inventory: inventory.Inventory{Jobs: []inventory.Job{{ID: "consumer", DependsOn: []string{"fetch"}}}}}
	s.Selection.Waves = []records.Wave{{ID: 2, Selected: []string{"consumer"}}, {ID: 1, Selected: []string{"fetch"}}}
	p := records.Progress{Jobs: []records.Job{{ID: "fetch", Wave: 1, Status: "blocked", Owner: "human", LastFailure: "missing-key"}}}
	r := s.summarize(p, nil)
	if r.Phase != "blocked" || r.Next == nil || *r.Next != (action{"fetch", "grant-key"}) || !slices.Equal(r.Selected, []string{"fetch", "consumer"}) {
		t.Fatal(r)
	}
	p.Jobs[0].Status = "implemented"
	if r := s.summarize(p, nil); r.Next == nil || *r.Next != (action{"fetch", "verify-job"}) {
		t.Fatal(r)
	}
}

func TestBlockedOrder(t *testing.T) {
	s := Scope{Inventory: inventory.Inventory{Jobs: []inventory.Job{{ID: "consumer", DependsOn: []string{"fetch"}}}}}
	s.Selection.Waves = []records.Wave{{ID: 1, Selected: []string{"consumer", "fetch"}}}
	p := records.Progress{Jobs: []records.Job{{ID: "consumer", Status: "blocked", Owner: "/private/user", LastFailure: "missing key in fixture JSON"}, {ID: "fetch", Status: "blocked", Owner: "human", LastFailure: "missing-access"}}}
	got := s.summarize(p, nil)
	if got.Next == nil || got.Next.Job != "fetch" {
		t.Errorf("wrong dependency: %+v", got.Next)
	}
	if got.Blocked[0].Actor != "agent" || got.Blocked[0].Obstacle == "missing-key" || len(got.HumanActions) != 1 {
		t.Errorf("unexpected credential request or leaked owner: %+v", got.Blocked)
	}
}

func TestCorrection(t *testing.T) {
	for _, tc := range []struct {
		rev       string
		extension int
		action    string
	}{{"old", 0, "resolve-findings"}, {"new", 0, "authorize-review"}, {"new", 4, "assign-reviewer"}} {
		report := Report{Findings: []string{"check access"}}
		report.choose(review.Event{Round: 3, Revision: "old"}, review.Result{Revision: tc.rev, ExtensionFor: tc.extension, Diagnostic: "stale"}, nil, func() error { return errors.New("stale") })
		if report.Next == nil || report.Next.Action != tc.action || len(report.Findings) != 1 {
			t.Errorf("wanted %s got %+v", tc.action, report)
		}
	}
}
