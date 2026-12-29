package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Tabs group individual missing properties behind one command or assertion.
func readBaseline() (map[string]bool, error) {
	keys := map[string]bool{}
	for field, data := range map[string]string{
		"dry_run_schema_incomplete": baselineDryRunSchemaIncomplete1,
		"dry_run_schema_missing":    baselineDryRunSchemaMissing1,
		"live_missing_dry_run":      baselineLiveMissingDryRun1,
		"live_missing_overwrite":    baselineLiveMissingOverwrite1 + baselineLiveMissingOverwrite2,
		"live_schema_drift":         baselineLiveSchemaDrift1 + baselineLiveSchemaDrift2 + baselineLiveSchemaDrift3,
		"live_weak_read_assertion":  baselineLiveWeakReadAssertion1,
		"schema_incomplete":         baselineSchemaIncomplete1 + baselineSchemaIncomplete2 + baselineSchemaIncomplete3,
		"skill_false_discovery":     baselineSkillFalseDiscovery1,
	} {
		for line := range strings.SplitSeq(strings.TrimSuffix(data, "\n"), "\n") {
			parts := strings.Split(line, "\t")
			if len(parts) == 1 {
				parts = append(parts, "")
			}
			for _, suffix := range parts[1:] {
				key := field + " " + parts[0] + strings.TrimRight(" "+suffix, " ")
				if parts[0] == "" || keys[key] {
					return nil, fmt.Errorf("%s: empty or duplicate baseline entry %q", field, key)
				}
				keys[key] = true
			}
		}
	}
	return keys, nil
}

func offline(parent, tool string) ([]result, error) {
	results, err := checkProviders(parent, tool)
	if err != nil {
		return nil, err
	}
	baseline, err := readBaseline()
	if err != nil {
		return nil, err
	}
	return results, ratchet(results, baseline, tool == "--all")
}

func debtKey(tool string, d records.Diagnostic) string {
	key := d.Job
	switch d.Field {
	case "live_schema_drift", "live_weak_read_assertion":
		key = tool + " " + d.Job + " " + d.Message
	case "schema_incomplete":
		key += " " + d.Message
	}
	return d.Field + " " + key
}

// Remove only exact matches, once each. An unmatched key means the debt disappeared or changed.
func ratchet(results []result, baseline map[string]bool, all bool) error {
	for i := range results {
		r := &results[i]
		r.Diagnostics = slices.DeleteFunc(r.Diagnostics, func(d records.Diagnostic) bool {
			key := debtKey(r.Tool, d)
			known := baseline[key]
			delete(baseline, key)
			return known
		})
	}
	if all && len(baseline) > 0 {
		return fmt.Errorf("remove stale baseline entries:\n%s", strings.Join(slices.Sorted(maps.Keys(baseline)), "\n"))
	}
	return nil
}
