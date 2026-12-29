package live

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func TestReviewPlanUsesAllKnownJobs(t *testing.T) {
	m, err := contract.ParseManifest([]byte(testSchemaManifest), "demo")
	must(t, err)
	for i, c := range m.Commands {
		if c.Path[len(c.Path)-1] == "write" {
			m.Commands[i].Flags = append(c.Flags, contract.Flag{Name: "force", Shorthand: "f"})
		}
	}
	m.Commands = slices.DeleteFunc(m.Commands, func(c contract.Command) bool { return c.Path[len(c.Path)-1] != "inspect" })
	const plan = `{
"Cases":[{"ID":"one","Assertions":[
{"Job":"inspect","ID":"count","Args":["inspect","--json"],"Expected":{"Fields":{"pages":1}}},
{"Job":"internal","ID":"extra","Args":["inspect","--json"],"Expected":{"Fields":{"pages":1}}}
]}]}`
	progress := records.Progress{Jobs: []records.Job{
		{ID: "inspect", Class: "command", Command: "demo inspect", Evidence: "live.json#inspect"},
		{ID: "internal", Class: "internal", Evidence: "live.json#internal"},
	}}
	required := map[string][]string{"inspect": {"count"}}
	if n, ds := ReviewPlan([]byte(plan), m, progress, required); n != 1 || len(ds) != 0 {
		t.Fatalf("known internal job or restricted selection failed: %d %+v", n, ds)
	}
	unknown := strings.Replace(plan, `"Job":"inspect"`, `"Job":"unknown"`, 1)
	if _, ds := ReviewPlan([]byte(unknown), m, progress, required); !slices.ContainsFunc(ds, func(d records.Diagnostic) bool { return d.Field == "plan" }) {
		t.Fatalf("accepted an assertion for an unknown job: %v", ds)
	}
}

func TestReviewPlanPreflightConsistency(t *testing.T) {
	field := map[string]any{"properties": map[string]any{"count": map[string]any{"type": "integer"}}}
	for _, tc := range []struct {
		name     string
		command  contract.Command
		args     []string
		expected Outcome
		equal    map[string]json.RawMessage
		want     string
	}{
		{"text fields", contract.Command{Path: []string{"demo", "read"}, Result: contract.Result{Kind: contract.ResultText}}, []string{"read", "--json"}, Outcome{Fields: map[string]any{"count": float64(1)}}, nil, "live_text_assertion"},
		{"text Equal", contract.Command{Path: []string{"demo", "read"}, Result: contract.Result{Kind: contract.ResultText}}, []string{"read", "--json"}, Outcome{Files: map[string]File{"out": {Exists: false}}}, map[string]json.RawMessage{"count": json.RawMessage("1")}, "live_text_assertion"},
		{"writer needs expected file", contract.Command{Path: []string{"demo", "write"}, Effects: &contract.Effects{UserWrites: true}, Result: contract.Result{Schema: field}}, []string{"write", "--json"}, Outcome{Fields: map[string]any{"count": float64(1)}}, nil, "live_missing_output"},
		{"non-report exit 78", contract.Command{Path: []string{"demo", "read"}, Result: contract.Result{Schema: field}}, []string{"read", "--json"}, Outcome{Exit: 78, Fields: map[string]any{"count": float64(1)}}, nil, "live_report_assertion"},
		{"dry-run report exit 78", contract.Command{Path: []string{"demo", "read"}, Modes: contract.Modes{DryRun: true}, Result: contract.Result{Kind: contract.ResultReport, Schema: field}}, []string{"read", "--dry-run", "--json"}, Outcome{Exit: 78, Fields: map[string]any{"count": float64(1)}}, nil, "live_report_assertion"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := tc.command
			command.Args = []contract.Arg{}
			command.Summary = "demo.command"
			m := contract.Manifest{Domain: "demo", Commands: []contract.Command{command}}
			progress := records.Progress{Jobs: []records.Job{{ID: "job", Class: "command", Command: strings.Join(command.Path, " ")}}}
			data, err := json.Marshal(struct{ Cases []Case }{Cases: []Case{{ID: "case", Assertions: []Assertion{{Job: "job", ID: "assertion", Args: tc.args, Expected: tc.expected, Equal: tc.equal}}}}})
			must(t, err)
			_, ds := ReviewPlan(data, m, progress, map[string][]string{"job": {"assertion"}})
			if !slices.ContainsFunc(ds, func(d records.Diagnostic) bool { return d.Field == tc.want }) {
				t.Fatalf("missing %s: %v", tc.want, ds)
			}
		})
	}
}

func TestReviewPlanRefusalMustBeRealRun(t *testing.T) {
	command := contract.Command{
		Path: []string{"demo", "write"}, Args: []contract.Arg{{Name: "output"}},
		Flags: []contract.Flag{{Name: "force"}}, Modes: contract.Modes{DryRun: true},
		Effects: &contract.Effects{UserWrites: true}, Result: contract.Result{Kind: contract.ResultText},
	}
	m := contract.Manifest{Domain: "demo", Commands: []contract.Command{command}}
	progress := records.Progress{Jobs: []records.Job{{ID: "write", Class: "command", Command: "demo write"}}}
	plan := struct {
		Fixtures map[string][]byte
		Cases    []Case
	}{Fixtures: map[string][]byte{"out": []byte("existing")}, Cases: []Case{{ID: "write", Assertions: []Assertion{{
		Job: "write", ID: "occupied", Args: []string{"write", "out", "--dry-run", "--json"},
		Expected: Outcome{Exit: 2, Code: "CONFIRMATION_REQUIRED", Files: map[string]File{"out": {Exists: true, Same: true}}},
	}}}}}
	data, err := json.Marshal(plan)
	must(t, err)
	_, ds := ReviewPlan(data, m, progress, map[string][]string{"write": {"occupied"}})
	if !slices.ContainsFunc(ds, func(d records.Diagnostic) bool { return d.Field == "live_missing_overwrite" }) {
		t.Fatalf("counted dry-run refusal as overwrite protection: %v", ds)
	}
}

func TestReviewPlanOutputMatchesExplicitDestination(t *testing.T) {
	command := contract.Command{
		Path: []string{"demo", "convert"}, Args: []contract.Arg{{Name: "input"}, {Name: "output"}},
		Flags: []contract.Flag{{Name: "force"}},
		Modes: contract.Modes{DryRun: true}, Effects: &contract.Effects{UserWrites: true},
		Result: contract.Result{Kind: contract.ResultText},
	}
	m := contract.Manifest{Domain: "demo", Commands: []contract.Command{command}}
	progress := records.Progress{Jobs: []records.Job{{ID: "convert", Class: "command", Command: "demo convert"}}}
	required := map[string][]string{"convert": {"dry", "occupied"}}
	plan := func(dryFile, destination, occupiedFile string) []byte {
		p := struct {
			Fixtures map[string][]byte
			Cases    []Case
		}{Fixtures: map[string][]byte{"sample.txt": []byte("input"), "kept.gz": []byte("existing"), "kept/item": []byte("existing")}, Cases: []Case{{ID: "gzip", Assertions: []Assertion{
			{Job: "convert", ID: "dry", Args: []string{"convert", "sample.txt", "out.gz", "--dry-run", "--json"}, Expected: Outcome{Files: map[string]File{dryFile: {Exists: dryFile == "sample.txt", Same: dryFile == "sample.txt"}}}},
			{Job: "convert", ID: "occupied", Args: []string{"convert", "sample.txt", destination, "--json"}, Expected: Outcome{Exit: 2, Code: "CONFIRMATION_REQUIRED", Files: map[string]File{occupiedFile: {Exists: true, Same: true}}}},
		}}}}
		data, err := json.Marshal(p)
		must(t, err)
		return data
	}
	if n, ds := ReviewPlan(plan("out.gz", "kept.gz", "kept.gz"), m, progress, required); n != 1 || len(ds) != 0 {
		t.Fatalf("correct output proofs: %d %+v", n, ds)
	}
	if n, ds := ReviewPlan(plan("out.gz", "kept", "kept/item"), m, progress, required); n != 1 || len(ds) != 0 {
		t.Fatalf("unchanged file inside the output folder: %d %+v", n, ds)
	}
	for _, tc := range []struct {
		name          string
		dry, occupied string
		want          string
	}{
		{"dry run only checks unchanged input", "sample.txt", "kept.gz", "live_missing_dry_run"},
		{"dry run checks an absent child of a file", "out.gz/other", "kept.gz", "live_missing_dry_run"},
		{"dry run checks a numbered sibling", "out-001.gz", "kept.gz", "live_missing_dry_run"},
		{"overwrite only checks unchanged input", "out.gz", "sample.txt", "live_missing_overwrite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, ds := ReviewPlan(plan(tc.dry, "kept.gz", tc.occupied), m, progress, required)
			if !slices.ContainsFunc(ds, func(d records.Diagnostic) bool { return d.Field == tc.want }) {
				t.Fatalf("missing %s: %v", tc.want, ds)
			}
		})
	}
}
