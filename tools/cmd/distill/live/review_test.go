package live

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func TestReviewPlan(t *testing.T) {
	m, err := contract.ParseManifest([]byte(testSchemaManifest), "demo")
	must(t, err)
	for i, c := range m.Commands {
		if c.Path[len(c.Path)-1] == "write" {
			m.Commands[i].Flags = append(c.Flags, contract.Flag{Name: "force", Shorthand: "f"})
		}
		if c.Path[len(c.Path)-1] == "inspect" {
			m.Commands[i].Result.Schema = map[string]any{"$defs": map[string]any{"answer": c.Result.Schema}, "$ref": "#/$defs/answer", "type": "object"}
		}
	}
	const plan = `{
	"Fixtures":{"taken":"YQ=="},
	"Cases":[{"ID":"demo","Assertions":[
	{"Job":"inspect","ID":"count","Args":["inspect","--json"],"Expected":{"Fields":{"pages":1}},"Equal":{"meta":{}}},
	{"Job":"write","ID":"preview","Args":["write","out","--dry-run","--json"],"Expected":{"Fields":{"planned":true},"Files":{"out":{"Exists":false}}}},
	{"Job":"write","ID":"occupied","Args":["write","taken","--json"],"Expected":{"Exit":2,"Code":"CONFIRMATION_REQUIRED","Files":{"taken":{"Exists":true,"Same":true}}}}
	]}]}`
	required := map[string][]string{"inspect": {"count"}, "write": {"preview", "occupied"}}
	progress := records.Progress{Jobs: []records.Job{
		{ID: "inspect", Class: "command", Command: "demo inspect", Evidence: "live.json#inspect"},
		{ID: "write", Class: "command", Command: "demo write", Evidence: "live:preview,occupied"},
	}}
	if n, ds := ReviewPlan([]byte(plan), m, progress, required); n != 2 || len(ds) != 0 {
		t.Fatalf("valid plan: %d %+v", n, ds)
	}
	restricted := map[string][]string{"inspect": {"count"}}
	if n, ds := ReviewPlan([]byte(plan), m, progress, restricted); n != 1 || len(ds) != 0 {
		t.Fatalf("restricted selection: %d %+v", n, ds)
	}
	for _, tc := range []struct{ old, new, field string }{
		{`"Fixtures"`, `"Unknown"`, "plan"},
		{`"count"`, `"Bad ID"`, "plan"},
		{`"pages":1`, `"pages":"bad"`, "plan"},
		{`["inspect"`, `["absent"`, "live_command"},
		{`["inspect"`, `["write"`, "live_command"},
		{`"pages":1`, `"typo":1`, "live_schema_drift"},
		{`"meta":{}`, `"removed":{}`, "live_schema_drift"},
		{`"planned":true`, `"output":true`, "live_schema_drift"},
		{`"Fields":{"pages":1}},"Equal":{"meta":{}}`, `"Files":{"taken":{"Exists":true,"Same":true}}}`, "live_weak_read_assertion"},
		{`"Exists":false`, `"Exists":true`, "live_missing_dry_run"},
		{`"--dry-run"`, `"--dry-run=false"`, "live_missing_dry_run"},
		{`"--dry-run"`, `"--label","--dry-run"`, "live_missing_dry_run"},
		{`"taken","--json"`, `"taken","--force","--json"`, "live_missing_overwrite"},
		{`"taken","--json"`, `"taken","-f","--json"`, "live_missing_overwrite"},
		{`"Same":true`, `"Same":false`, "live_missing_overwrite"},
		{`"Exit":2`, `"Exit":1`, "live_missing_overwrite"},
		{`"CONFIRMATION_REQUIRED"`, `"DEMO_BAD"`, "live_missing_overwrite"},
		{`"Assertions":`, `"Skip":true,"Assertions":`, "live_missing_overwrite"},
		{`"occupied"`, `"different"`, "evidence"},
	} {
		data := strings.Replace(plan, tc.old, tc.new, 1)
		if !json.Valid([]byte(data)) {
			t.Fatal(data)
		}
		n, ds := ReviewPlan([]byte(data), m, progress, required)
		if !slices.ContainsFunc(ds, func(d records.Diagnostic) bool { return d.Field == tc.field }) {
			t.Errorf("%s: want %s, got %v", tc.new, tc.field, ds)
		}
		if tc.field == "evidence" && n != 1 {
			t.Errorf("incomplete assertion set counted: %d", n)
		}
	}
}

func TestReviewPlanAnswers(t *testing.T) {
	field := map[string]any{"properties": map[string]any{"count": map[string]any{"type": "integer"}}}
	for _, tc := range []struct {
		name   string
		kind   contract.ResultKind
		schema map[string]any
		check  string
		drift  bool
	}{
		{"text read", contract.ResultText, nil, `"Expected":{"Files":{"out":{"Exists":false}}}`, false},
		{"oneOf", contract.ResultObject, map[string]any{"oneOf": []any{field}}, `"Expected":{"Fields":{"count":1}}`, false},
		{"anyOf", contract.ResultObject, map[string]any{"anyOf": []any{field}}, `"Equal":{"count":1}`, false},
		{"report", contract.ResultReport, field, `"Expected":{"Exit":78,"Fields":{"count":1}}`, false},
		{"report drift", contract.ResultReport, field, `"Expected":{"Exit":78},"Equal":{"typo":1}`, true},
		{"batch results", contract.ResultBatch, field, `"Equal":{"results":[]}`, false},
		{"batch drift", contract.ResultBatch, field, `"Equal":{"typo":[]}`, true},
		{"object results", contract.ResultObject, field, `"Equal":{"results":[]}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := contract.Manifest{Domain: "demo", Commands: []contract.Command{{
				Path: []string{"demo", "read"}, Effects: &contract.Effects{},
				Result: contract.Result{Kind: tc.kind, Schema: tc.schema},
			}}}
			data := `{"Cases":[{"ID":"demo","Assertions":[{"Job":"read","ID":"check","Args":["read","--json"],` + tc.check + `}]}]}`
			progress := records.Progress{Jobs: []records.Job{{ID: "read", Class: "command", Command: "demo read"}}}
			n, ds := ReviewPlan([]byte(data), m, progress, map[string][]string{"read": {"check"}})
			if n != 1 || tc.drift && (len(ds) != 1 || ds[0].Field != "live_schema_drift") || !tc.drift && len(ds) != 0 {
				t.Fatalf("planned %d, diagnostics %v, want drift %v", n, ds, tc.drift)
			}
		})
	}
}

func TestEvidenceReferences(t *testing.T) {
	workspace := records.Progress{Jobs: []records.Job{{ID: "inspect", Evidence: "live:one"}}}
	cases := []Case{{Assertions: []Assertion{{Job: "other", ID: "one"}}}}
	if CheckEvidence(workspace, cases) == nil {
		t.Fatal("credited another job")
	}
	cases[0].Assertions[0].Job = "inspect"
	must(t, CheckEvidence(workspace, cases))
	cases[0].Skip = true
	if CheckEvidence(workspace, cases) == nil {
		t.Fatal("credited a skipped assertion")
	}
	ids := map[string]bool{"one": true, "two": true}
	for input, want := range map[string]bool{
		"live.json#inspect": true, "live.json#other": false, "live.json#": false,
		"live:one,two": true, "live:one,absent": false, "live:": false, "live:one,": false,
		"providers/demo/live.json:12": true, "live.json": true,
	} {
		row := records.Job{ID: "inspect", Evidence: input}
		if validEvidence(row, ids) != want {
			t.Errorf("evidence %s: want %v", input, want)
		}
	}
}
