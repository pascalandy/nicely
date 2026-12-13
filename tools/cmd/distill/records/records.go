// Package records validates distillation TOML without executing a provider or changing its files.
package records

import (
	"fmt"
	"regexp"
	"slices"
)

var jobID = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func IsID(id string) bool { return jobID.MatchString(id) }

func IsExclusionReason(reason string) bool {
	return slices.Contains([]string{"deprecated", "duplicate", "interactive", "tool-upkeep", "excluded-by-human"}, reason)
}

var gapNames = []string{"no-machine-output", "exit-lies", "create-repeats", "no-finish-check", "late-job", "prompt", "self-update", "rate-limit", "out-of-credit", "partial-batch"}

type Diagnostic struct {
	File, Field, Job, Message string
}

type Versions struct {
	FormatVersion, ContractVersion int
}

type Progress struct {
	Versions
	Skill, SelectionSHA256 string
	Waves                  []Wave
	Jobs                   []Job
}

type Selection struct {
	Versions
	InventorySHA256, Request, PreviousSHA256, Approval string
	Waves                                              []Wave
}

type Wave struct {
	ID       int
	Chosen   string
	Selected []string
}

type Job struct {
	ID, Source, Class, Command, Use, Status, ToolVersion string
	Owner, Evidence, LastFailure, Gap, Reason, Quote     string
	Flags                                                []string
	Wave                                                 int
}

func DecodeProgress(file string, data []byte) (Progress, []Diagnostic) {
	r, issues := ParseTable(file, data)
	if issues != nil {
		return Progress{}, issues
	}
	p := Progress{Skill: r.Hash("skill", 40, true)}
	_, format := r.data["format_version"]
	_, contract := r.data["contract_version"]
	if format || contract {
		p.Versions = r.ReadVersions()
		p.SelectionSHA256 = r.Hash("selection_sha256", 64, true)
	} else {
		p.Waves = readWaves(r, false)
	}
	ids, pairs := map[string]bool{}, map[string]bool{}
	for _, row := range r.Tables("jobs", true) {
		j := readJob(row)
		if ids[j.ID] {
			row.Issue("id", "duplicate job ID")
		}
		pair := fmt.Sprintf("%q %q", j.Source, j.Flags)
		if pairs[pair] {
			row.Issue("flags", "duplicate source and ordered flags")
		}
		ids[j.ID], pairs[pair] = true, true
		p.Jobs = append(p.Jobs, j)
	}
	r.Finish()
	return p, *r.issues
}

func DecodeSelection(file string, data []byte) (Selection, []Diagnostic) {
	r, issues := ParseTable(file, data)
	if issues != nil {
		return Selection{}, issues
	}
	s := Selection{Versions: r.ReadVersions(), InventorySHA256: r.Hash("inventory_sha256", 64, true), Request: r.String("request", true)}
	s.PreviousSHA256, s.Approval = r.Hash("previous_sha256", 64, false), r.String("approval", false)
	if (s.PreviousSHA256 == "") != (s.Approval == "") {
		r.Issue("approval", "replacement needs both previous_sha256 and explicit human approval")
	}
	s.Waves = readWaves(r, true)
	if len(s.Waves) == 0 {
		r.Issue("waves", "selection needs a nonempty wave")
	} else {
		first := 0
		for i, wave := range s.Waves {
			if wave.ID < s.Waves[first].ID {
				first = i
			}
		}
		if s.Waves[first].Chosen != s.Request {
			r.Issue(fmt.Sprintf("waves[%d].chosen", first), "earliest wave must preserve the original request")
		}
	}
	r.Finish()
	return s, *r.issues
}

func readWaves(r Table, selected bool) []Wave {
	var waves []Wave
	ids, jobs := map[int]bool{}, map[string]bool{}
	for _, row := range r.Tables("waves", true) {
		row.job = ""
		w := Wave{ID: row.Positive("id", true), Chosen: row.String("chosen", true)}
		if ids[w.ID] {
			row.Issue("id", "duplicate wave ID")
		}
		ids[w.ID] = true
		if selected {
			w.Selected = row.Strings("selected", true, false)
			if len(w.Selected) == 0 {
				row.Issue("selected", "selection must not be empty")
			}
			for _, id := range w.Selected {
				if !IsID(id) || jobs[id] {
					row.WithJob(id).Issue("selected", "invalid or duplicate selected job ID")
				}
				jobs[id] = true
			}
		}
		row.Finish()
		waves = append(waves, w)
	}
	return waves
}

func readJob(r Table) Job {
	j := Job{ID: r.String("id", true), Source: r.String("source", true), Status: r.String("status", true)}
	if !IsID(j.ID) {
		r.Issue("id", "expected lowercase job words joined by hyphens")
	}
	if !slices.Contains([]string{"missing", "implemented", "tested", "blocked", "out-of-scope"}, j.Status) {
		r.Issue("status", "unknown job status")
	}
	active := slices.Contains([]string{"implemented", "tested", "blocked"}, j.Status)
	j.Class, j.Flags = r.String("class", j.Status != "out-of-scope"), r.Strings("flags", false, false)
	if j.Class != "" && j.Class != "command" && j.Class != "internal" {
		r.Issue("class", "expected command or internal")
	}
	j.Command = r.String("command", j.Class == "command" && (j.Status == "implemented" || j.Status == "tested"))
	j.Use, j.Wave, j.Owner = r.String("use", j.Class == "internal"), r.Positive("wave", active), r.String("owner", active)
	j.ToolVersion, j.Evidence = r.String("tool_version", j.Status == "tested"), r.String("evidence", j.Status == "tested")
	j.LastFailure = r.String("last_failure", j.Status == "blocked")
	if _, present := r.data["last_failure"]; present && j.Status == "tested" {
		r.Issue("last_failure", "tested jobs cannot retain an active failure")
	}
	j.Gap, j.Reason, j.Quote = r.String("gap", false), r.String("reason", j.Status == "out-of-scope"), r.String("quote", false)
	if j.Status == "out-of-scope" && !IsExclusionReason(j.Reason) {
		r.Issue("reason", "unknown exclusion reason")
	}
	if r.Has("reason") && j.Status != "out-of-scope" {
		r.Issue("reason", "exclusion reason requires out-of-scope status")
	}
	if r.Has("quote") && (j.Status != "out-of-scope" || j.Reason != "excluded-by-human") {
		r.Issue("quote", "quote requires a human exclusion")
	}
	if j.Reason == "excluded-by-human" && j.Quote == "" {
		r.Issue("quote", "human exclusion requires the original words")
	}
	if j.Gap != "" && (!slices.Contains(gapNames, j.Gap) || (j.Gap == "prompt" && (j.Status != "out-of-scope" || j.Reason != "interactive")) || (j.Gap != "prompt" && j.Status != "blocked")) {
		r.Issue("gap", "unknown gap or incompatible status; prompt requires an interactive exclusion")
	}
	r.Finish()
	return j
}
