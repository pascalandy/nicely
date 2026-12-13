package inventory

import (
	"fmt"
	"maps"
	"slices"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

func checkCoverage(root records.Table, inv Inventory, jobs map[string]Job, items map[string]string, sources map[string]bool, rows []records.Table) {
	seen, covered, pairs, assertions, encryption := map[string]bool{}, map[string]bool{}, map[string]string{}, map[string]string{}, map[string]bool{}
	for _, c := range inv.Coverage {
		if slices.Contains(c.Flags, "--encrypt") && (c.Target == "result" || c.Target == "variant") {
			encryption[c.Job] = true
		}
	}
	for i, c := range inv.Coverage {
		r, j := rows[i], jobs[c.Job]
		if !identifier.MatchString(c.ID) || seen[c.ID] {
			r.Issue("id", "invalid or duplicate coverage ID")
		}
		if !sources[c.SourceID] {
			r.Issue("source_id", "unknown source ID")
		}
		if items[c.ID] == "" || items[c.ID] != c.SourceID {
			r.Issue("id", "source item does not belong to this source")
		}
		if !slices.Contains([]string{"operation", "flag", "example"}, c.Kind) {
			r.Issue("kind", "unknown source item kind")
		}
		if j.ID == "" {
			r.Issue("job", "coverage names no inventory job")
		}
		switch c.Target {
		case "result":
			if j.Class != "command" || j.Reason != "" {
				r.Issue("target", "result coverage requires an eligible command job")
			}
		case "variant", "parameter":
			if j.ID == "" || j.Reason != "" {
				r.Issue("target", "an effect requires an eligible job")
			}
		case "internal":
			if j.Class != "internal" || j.Reason != "" {
				r.Issue("target", "internal coverage requires an eligible internal job")
			}
		case "exclusion":
			if j.Reason == "" {
				r.Issue("target", "exclusion requires a justified excluded job")
			}
		default:
			r.Issue("target", "unknown coverage target")
		}
		if inv.Tool.Executable == "qpdf" && c.Target != "exclusion" && c.Kind == "flag" && slices.Contains(c.Flags, "--accessibility") && (c.Target != "parameter" || !encryption[c.Job]) {
			r.Issue("target", "qpdf accessibility must be a parameter of encryption")
		}
		pair := fmt.Sprintf("%q %q", c.Source, c.Flags)
		if other := pairs[pair]; other != "" && other != c.Job {
			r.Issue("flags", "duplicate source and ordered flags across jobs: "+other)
		}
		pairs[pair] = c.Job
		if c.Assertion != "" {
			key, effect := c.Job+"\x00"+c.Assertion, c.Target+"\x00"+c.Name
			if other := assertions[key]; other != "" && other != effect {
				r.Issue("assertion", "each distinct effect requires its own assertion")
			}
			assertions[key] = effect
		}
		seen[c.ID], covered[c.Job] = true, true
	}
	for _, id := range slices.Sorted(maps.Keys(items)) {
		if !seen[id] {
			root.Issue("coverage."+id, "missing source item coverage: "+id)
		}
	}
	for _, j := range inv.Jobs {
		if !covered[j.ID] {
			root.WithJob(j.ID).Issue("coverage", "inventory job has no source coverage")
		}
	}
}
