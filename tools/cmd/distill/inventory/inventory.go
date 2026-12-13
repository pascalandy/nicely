// Package inventory checks source coverage and resolves explicit tool identities without writing records.
package inventory

import (
	"io/fs"
	"regexp"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

var identifier = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

type Tool struct {
	Requested, Executable, PublicName, Version string
}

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
	Sources  []Source
	Jobs     []Job
	Coverage []Coverage
}

func Decode(file string, data []byte) (Inventory, []records.Diagnostic) {
	r, ds := records.ParseTable(file, data)
	if ds != nil {
		return Inventory{}, ds
	}
	inv := Inventory{Versions: r.ReadVersions()}
	t := r.Table("tool", true)
	inv.Tool = Tool{t.String("requested", true), t.String("executable", true), t.String("public_name", true), t.String("version", true)}
	if !identifier.MatchString(inv.Tool.PublicName) {
		t.Issue("public_name", "expected a lowercase provider name")
	}
	t.Finish()
	items, sourceIDs := map[string]string{}, map[string]bool{}
	for _, table := range r.Tables("sources", true) {
		table = table.WithJob("")
		s := Source{ID: table.String("id", true), Kind: table.String("kind", true), Revision: table.String("revision", true), SHA256: table.Hash("sha256", 64, true), Location: table.String("location", true), Items: table.Strings("items", true, true)}
		if !identifier.MatchString(s.ID) || sourceIDs[s.ID] {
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
			if !identifier.MatchString(id) || items[id] != "" {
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
		if !identifier.MatchString(j.ID) || jobs[j.ID].ID != "" {
			table.Issue("id", "invalid or duplicate job ID")
		}
		if j.Class != "command" && j.Class != "internal" {
			table.Issue("class", "expected command or internal")
		}
		if j.Reason != "" && !slices.Contains([]string{"deprecated", "duplicate", "interactive", "tool-upkeep", "excluded-by-human"}, j.Reason) {
			table.Issue("reason", "unknown exclusion reason")
		}
		if j.Reason == "excluded-by-human" && j.Quote == "" {
			table.Issue("quote", "human exclusion requires its original words")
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
