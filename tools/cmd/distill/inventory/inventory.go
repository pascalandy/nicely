// Package inventory checks source coverage and resolves explicit tool identities without writing records.
package inventory

import (
	"io/fs"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

type Tool struct {
	Requested, Executable, PublicName, Version string
}

// Program is a second program that the tool or its provider calls.
type Program struct{ Executable, Version string }

type Source struct {
	ID, Kind, Revision, SHA256, Location string
	Items                                []string
}

type Job struct {
	ID, Class, Reason, Quote string
	DependsOn                []string
}

type Coverage struct {
	ID, SourceID, Kind, Source, Target, Job, Name, Assertion string
	Flags                                                    []string
}

type Inventory struct {
	records.Versions
	Tool     Tool
	Programs []Program
	Sources  []Source
	Jobs     []Job
	Coverage []Coverage
}

// ProgramVersions maps each second program to its approved version.
func (inv Inventory) ProgramVersions() map[string]string {
	versions := map[string]string{}
	for _, p := range inv.Programs {
		versions[p.Executable] = p.Version
	}
	return versions
}

func Decode(file string, data []byte) (Inventory, []records.Diagnostic) {
	r, ds := records.ParseTable(file, data)
	if ds != nil {
		return Inventory{}, ds
	}
	inv := Inventory{Versions: r.ReadVersions()}
	t := r.Table("tool", true)
	inv.Tool = Tool{t.String("requested", true), t.String("executable", true), t.String("public_name", true), t.String("version", true)}
	if !validProviderName(inv.Tool.PublicName) {
		t.Issue("public_name", "expected one or two lowercase provider words joined by a hyphen")
	}
	t.Finish()
	programs := map[string]bool{inv.Tool.Executable: true}
	for _, table := range r.Tables("programs", false) {
		p := Program{table.String("executable", true), table.String("version", true)}
		if programs[p.Executable] {
			table.Issue("executable", "name each second program once, and not the tool itself")
		}
		programs[p.Executable] = true
		table.Finish()
		inv.Programs = append(inv.Programs, p)
	}
	items, sourceIDs := map[string]string{}, map[string]bool{}
	for _, table := range r.Tables("sources", true) {
		table = table.WithJob("")
		s := Source{ID: table.String("id", true), Kind: table.String("kind", true), Revision: table.String("revision", true), SHA256: table.Hash("sha256", 64, true), Location: table.String("location", true), Items: table.Strings("items", true, true)}
		if !records.IsID(s.ID) || sourceIDs[s.ID] {
			table.Issue("id", "invalid or duplicate source ID")
		}
		if !slices.Contains([]string{"help", "manual", "openapi", "graphql", "docs"}, s.Kind) {
			table.Issue("kind", "unknown source kind")
		}
		if !fs.ValidPath(s.Location) {
			table.Issue("location", "expected a relative saved-source path")
		}
		sourceIDs[s.ID] = true
		for _, id := range s.Items {
			if !records.IsID(id) || items[id] != "" {
				table.Issue("items", "invalid or duplicate source item ID")
			}
			items[id] = s.ID
		}
		table.Finish()
		inv.Sources = append(inv.Sources, s)
	}
	jobs := map[string]Job{}
	jobRows := r.Tables("jobs", true)
	for _, table := range jobRows {
		j := Job{ID: table.String("id", true), Class: table.String("class", true), Reason: table.String("reason", false), Quote: table.String("quote", false), DependsOn: table.Strings("depends_on", true, true)}
		if !records.IsID(j.ID) || jobs[j.ID].ID != "" {
			table.Issue("id", "invalid or duplicate job ID")
		}
		if j.Class != "command" && j.Class != "internal" {
			table.Issue("class", "expected command or internal")
		}
		if j.Reason != "" && !records.IsExclusionReason(j.Reason) {
			table.Issue("reason", "unknown exclusion reason")
		}
		if j.Reason == "excluded-by-human" && j.Quote == "" {
			table.Issue("quote", "human exclusion requires its original words")
		}
		if table.Has("quote") && j.Reason != "excluded-by-human" {
			table.Issue("quote", "quote requires a human exclusion")
		}
		table.Finish()
		jobs[j.ID], inv.Jobs = j, append(inv.Jobs, j)
	}
	coverageRows := r.Tables("coverage", true)
	for i, table := range coverageRows {
		table = table.WithJob("")
		c := Coverage{Job: table.String("job", true)}
		table = table.WithJob(c.Job)
		coverageRows[i] = table
		c.ID, c.SourceID, c.Kind, c.Source = table.String("id", true), table.String("source_id", true), table.String("kind", true), table.String("source", true)
		c.Target, c.Flags = table.String("target", true), table.Strings("flags", true, false)
		effect := c.Target == "variant" || c.Target == "parameter"
		c.Name, c.Assertion = table.String("name", effect), table.String("assertion", effect)
		if c.Assertion != "" && !records.IsID(c.Assertion) {
			table.Issue("assertion", "expected an assertion ID")
		}
		table.Finish()
		inv.Coverage = append(inv.Coverage, c)
	}
	checkCoverage(r, inv, jobs, items, sourceIDs, coverageRows)
	state := map[string]int{}
	var acyclic func(string) bool
	acyclic = func(id string) bool {
		if state[id] != 0 {
			return state[id] == 2
		}
		state[id] = 1
		for _, dep := range jobs[id].DependsOn {
			if !acyclic(dep) {
				state[id] = 3
				return false
			}
		}
		state[id] = 2
		return true
	}
	for i, j := range inv.Jobs {
		for _, dep := range j.DependsOn {
			if jobs[dep].ID == "" {
				jobRows[i].Issue("depends_on", "dependency names no inventory job: "+dep)
			}
		}
		if !acyclic(j.ID) {
			jobRows[i].Issue("depends_on", "dependency cycle")
		}
	}
	return inv, r.Finish()
}
