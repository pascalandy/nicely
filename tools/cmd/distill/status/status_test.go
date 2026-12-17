package status

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/review"

	"github.com/pascalandy/nicely/tools/cmd/distill/inventory"
	"github.com/pascalandy/nicely/tools/cmd/distill/live"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Simulate already validated evidence for the documented 66/67 example.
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
		report.choose(review.Event{Round: 3, Revision: "old"}, review.Result{Revision: tc.rev, ExtensionFor: tc.extension, Diagnostic: "stale"}, tc.rev, nil, func() error { return errors.New("stale") })
		if report.Next == nil || report.Next.Action != tc.action || len(report.Findings) != 1 {
			t.Errorf("wanted %s got %+v", tc.action, report)
		}
	}
}

func TestExtensionRevision(t *testing.T) {
	r := Report{}
	checks := review.Result{Revision: "newer", ExtensionFor: 4, Diagnostic: "stale"}
	r.choose(review.Event{Revision: "old", Round: 3}, checks, "authorized", nil, func() error { return errors.New("stale") })
	if r.Next == nil || r.Next.Action != "restore-authorized-revision" || len(r.Blocked) != 1 || r.Blocked[0].Actor != "coordinator" || !strings.Contains(r.Blocked[0].Fix, "authorized") {
		t.Fatalf("did not block stale authorization: %+v", r)
	}
}

func TestCreditNeedsAddedAssertions(t *testing.T) {
	required := map[string][]string{"convert": {"convert"}, "probe": {"probe"}}
	plan := []live.Case{{ID: "all", Assertions: []live.Assertion{{Job: "convert", ID: "convert"}, {Job: "convert", ID: "occupied"}, {Job: "probe", ID: "probe"}}}}
	passed := map[string]bool{"convert/convert": true, "convert/occupied": true, "probe/probe": true}
	if got := credit(required, plan, passed); !got["convert"] || !got["probe"] {
		t.Fatalf("lost credit: %v", got)
	}
	// An added assertion with an invalid receipt removes the credit of its job only.
	passed["convert/occupied"] = false
	if got := credit(required, plan, passed); got["convert"] || !got["probe"] {
		t.Fatalf("credited a job with a failed added assertion: %v", got)
	}
	passed["convert/occupied"], passed["convert/convert"] = true, false
	if got := credit(required, plan, passed); got["convert"] {
		t.Fatal("credited a job without its approved assertion")
	}
	// An approved assertion that the plan no longer holds earns nothing.
	if got := credit(required, plan[:0], map[string]bool{}); got["convert"] || got["probe"] {
		t.Fatalf("credited an empty plan: %v", got)
	}
}
