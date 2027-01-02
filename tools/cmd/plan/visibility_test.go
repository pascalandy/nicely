package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/internal/markdowntest"
)

func TestReaderVisibility(t *testing.T) {
	root := t.TempDir()
	save := func(file, text string) string { p := filepath.Join(root, file); write(t, p, text); return p }
	save("demo.md", "demo")
	markdowntest.Cases{
		"links":   {Item: "[demo](demo.md)", Sees: func(s string) bool { return len(links(s)) > 0 }},
		"anchors": {Item: "## Demo", Sees: func(s string) bool { return slices.Contains(anchors(save("heading.md", s)), "demo") }},
		"decisionProblems": {Item: "## Context", Sees: func(s string) bool {
			return !slices.Contains(decisionProblems("sample.md", "D001", s), "sample.md: missing ## Context")
		}},
		"extractSentences": {Item: strings.Repeat("word ", 26), Sees: func(s string) bool {
			for _, sentence := range extractSentences("demo.md", []byte(s)) {
				if sentence.words > 25 {
					return true
				}
			}
			return false
		}},
		"checkProse": {Item: "Check \u2014 this.", Sees: func(s string) bool { return len(checkProse("demo.md", s, nil)) > 0 }},
		"outline":    {Item: "## Demo", Sees: func(s string) bool { _, levels := outline(s); return len(levels) > 0 }},
		"newClaims":  {Item: "Status: done", Sees: func(s string) bool { save(milestoneDir+"/item.md", s); return len(newClaims(root).done) > 0 }},
		"check":      {Item: "Two items:\n\n- One", Sees: func(s string) bool { return len((claims{}).check("demo.md", s)) > 0 }},
		"knownCodes": {Item: "## Codes\n\n| Code |\n|---|\n| `DEMO_CODE` |", Sees: func(s string) bool {
			save("docs/reference/contract/demo.md", s)
			m, err := knownCodes(root)
			if err != nil {
				t.Fatal(err)
			}
			return m["DEMO_CODE"]
		}},
		"parseProviderTable": {Item: "## First-party providers\n\n| Provider | Kind | Required programs | Conditional programs | Keys |\n|---|---|---|---|---|\n| demo | tool | none | none | none |", Sees: func(s string) bool { m, _ := parseProviderTable(s); _, ok := m["demo"]; return ok }},
		"parseSkillTable":    {Item: "## Bundled skills\n\n| Skill |\n|---|\n| demo |", Sees: func(s string) bool { return parseSkillTable(s)["demo"] }},
		"readRules": {Item: "| Enforced by |\n|---|\n| Prose only |", Sees: func(s string) bool {
			var index ruleIndex
			readRules(root, "index.md", s, &index, map[string]bool{}, map[string]string{})
			return index.rules > 0
		}},
		"definitions": {Item: "[demo]: demo.md", Sees: func(s string) bool { return definitions(s)["demo"] != "" }},
		"supportCode": {Item: "## Support code\n\n[demo](../../../demo.md)", Sees: func(s string) bool { save(coreRules+"/README.md", s); return supportCode(root)["demo.md"] }},
		"startupReadingSet": {Item: "| File | Read when |\n|---|---|\n| [demo](demo.md) | Every session |", Sees: func(s string) bool {
			save("AGENTS.md", s)
			entries, _, err := startupReadingSet(root)
			if err != nil {
				t.Fatal(err)
			}
			return len(entries) > 1
		}},
		"missingAxes":        {Item: "## Report\n\n1. Automation: sample", Sees: func(s string) bool { return !slices.Contains(missingAxes(s), "Report: Automation") }},
		"correctionProblems": {Item: "## Corrections\n\n| Level | Owner |\n|---|---|\n| 2 | A |", Sees: func(s string) bool { return len(correctionProblems(s)) == 0 }},
	}.Check(t)
}
