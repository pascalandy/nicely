package live

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// ReviewPlan checks the full committed plan. A restricted selection counts only its own required assertions.
// A nil input means an unfinished provider has no plan yet. Its writing commands still need safety coverage.
func ReviewPlan(data []byte, m contract.Manifest, progress records.Progress, required map[string][]string) (int, []records.Diagnostic) {
	var ds []records.Diagnostic
	issue := func(field, job, msg string) {
		ds = append(ds, records.Diagnostic{File: "live.json", Field: field, Job: job, Message: msg})
	}
	var plan pinnedPlan
	if data != nil {
		var err error
		plan, err = decodePlan(data)
		if err == nil {
			known := make(map[string][]string, len(progress.Jobs))
			for _, row := range progress.Jobs {
				known[row.ID] = []string{row.ID}
			}
			err = validatePlan(plan.plan(), known)
		}
		if err != nil {
			issue("plan", "", err.Error())
			return 0, ds
		}
	}
	commands := map[string]string{}
	for _, row := range progress.Jobs {
		if row.Class == "command" {
			commands[row.ID] = row.Command
		}
	}
	ids := activeIDs(plan.Cases)
	dry, refused := map[string]bool{}, map[string]bool{}
	for _, c := range plan.Cases {
		for _, a := range c.Assertions {
			cmd, ok := declared(m, a.Args)
			path := strings.Join(cmd.Path, " ")
			if want := commands[a.Job]; !ok || want != "" && want != path {
				issue("live_command", a.Job, a.ID+": expected the declared command of this job")
				continue
			}
			mode := isDryRun(cmd, a.Args)
			kind, schema := cmd.Answer(mode)
			report := kind == contract.ResultReport && a.Expected.Exit == int(contract.ExitHuman) && a.Expected.Code == ""
			if kind == contract.ResultText && a.Expected.Exit == 0 && (len(a.Expected.Fields) != 0 || len(a.Equal) != 0) {
				issue("live_text_assertion", a.Job, a.ID+" "+path+": text results cannot assert JSON fields")
			}
			if a.Expected.Exit == int(contract.ExitHuman) && a.Expected.Code == "" && !report {
				issue("live_report_assertion", a.Job, a.ID+" "+path+": exit 78 without a code needs a non-dry-run report")
			}
			if cmd.DeclaredEffects().UserWrites && a.Expected.Exit == 0 && len(a.Expected.Files) == 0 {
				issue("live_missing_output", a.Job, a.ID+" "+path+": a successful writer needs an expected file")
			}
			if kind != contract.ResultText && (a.Expected.Exit == 0 || report) {
				if a.Expected.Exit == 0 && !cmd.DeclaredEffects().UserWrites && len(a.Expected.Fields)+len(a.Equal) == 0 {
					issue("live_weak_read_assertion", a.Job, a.ID+" "+path)
				}
				root, err := contract.ResolveSchema(schema)
				if err != nil && schema != nil {
					issue("live_schema", a.Job, a.ID+": "+err.Error())
					continue
				}
				keys := slices.AppendSeq(slices.Collect(maps.Keys(a.Expected.Fields)), maps.Keys(a.Equal))
				slices.Sort(keys)
				for _, key := range keys {
					if kind == contract.ResultBatch && key == "results" {
						continue
					}
					if !hasProperty(root, key) {
						issue("live_schema_drift", a.Job, fmt.Sprintf("%s %s dry_run=%t missing %q", a.ID, path, mode, key))
					}
				}
			}
			if c.Skip {
				continue
			}
			output, explicit := explicitOutput(cmd, a.Args)
			multipleOutputs := explicit && len(a.Expected.Files) > 0 && multipleDestinations(cmd.Result.Schema)
			for name, f := range a.Expected.Files {
				matchesOutput := !explicit || outputFile(output, name, multipleOutputs) || f.Same && unchangedChild(output, name)
				if mode && a.Expected.Exit == 0 && matchesOutput && (!f.Exists || f.Same) {
					dry[path] = true
				}
				if !mode && a.Expected.Exit == 2 && a.Expected.Code == "CONFIRMATION_REQUIRED" && matchesOutput && f.Exists && f.Same && !booleanFlag(cmd, a.Args, "force") {
					refused[path] = true
				}
			}
		}
	}
	for _, cmd := range m.Commands {
		if !m.Runs(cmd) || !cmd.DeclaredEffects().UserWrites {
			continue
		}
		path := strings.Join(cmd.Path, " ")
		if cmd.Modes.DryRun && !dry[path] {
			issue("live_missing_dry_run", path, "prove an absent or unchanged output on dry run")
		}
		if slices.ContainsFunc(cmd.Flags, func(f contract.Flag) bool { return f.Name == "force" }) && !refused[path] {
			issue("live_missing_overwrite", path, "prove refusal with an unchanged occupied fixture")
		}
	}
	for _, row := range progress.Jobs {
		if row.Status == "tested" && slices.ContainsFunc(required[row.ID], func(id string) bool { return !ids[row.ID][id] }) {
			issue("live_missing_assertion", row.ID, "restore required assertions for the tested job")
		}
		if !validEvidence(row, ids[row.ID]) {
			ds = append(ds, records.Diagnostic{File: "progress.toml", Field: "evidence", Job: row.ID, Message: "reference active assertions for this job in live.json"})
		}
	}
	planned := 0
	for job, need := range required {
		if len(need) > 0 && !slices.ContainsFunc(need, func(id string) bool { return !ids[job][id] }) {
			planned++
		}
	}
	return planned, ds
}

func hasProperty(schema map[string]any, key string) bool {
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props[key]; ok {
		return true
	}
	// Resolving a reference with siblings produces allOf branches.
	for _, keyword := range []string{"allOf", "oneOf", "anyOf"} {
		branches, _ := schema[keyword].([]any)
		for _, branch := range branches {
			child, _ := branch.(map[string]any)
			if hasProperty(child, key) {
				return true
			}
		}
	}
	return false
}

func activeIDs(cases []Case) map[string]map[string]bool {
	ids := map[string]map[string]bool{}
	for _, c := range cases {
		if c.Skip {
			continue
		}
		for _, a := range c.Assertions {
			if ids[a.Job] == nil {
				ids[a.Job] = map[string]bool{}
			}
			ids[a.Job][a.ID] = true
		}
	}
	return ids
}

// CheckEvidence checks workspace references before crediting the reviewed candidate's receipts.
func CheckEvidence(p records.Progress, cases []Case) error {
	ids := activeIDs(cases)
	for _, row := range p.Jobs {
		if !validEvidence(row, ids[row.ID]) {
			return fmt.Errorf("%s: reference active assertions for this job in live.json", row.ID)
		}
	}
	return nil
}

func validEvidence(row records.Job, ids map[string]bool) bool {
	if job, ok := strings.CutPrefix(row.Evidence, "live.json#"); ok {
		return job == row.ID && len(ids) > 0
	}
	if list, ok := strings.CutPrefix(row.Evidence, "live:"); ok {
		for id := range strings.SplitSeq(list, ",") {
			if !ids[strings.TrimSpace(id)] {
				return false
			}
		}
	}
	return true
}
