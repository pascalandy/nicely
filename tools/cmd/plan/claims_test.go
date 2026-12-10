package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// claimFixtures writes a done milestone, an active one, and the AGENTS.md of
// the docs tests into root.
func claimFixtures(t *testing.T, root string) {
	t.Helper()
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
	write(t, filepath.Join(root, milestoneDir, "M18-extension-template.md"), "# M18 Extension template\n\nStatus: done\nVersion: v0.18.0\n")
	write(t, filepath.Join(root, milestoneDir, "M17-inventory.md"), "# M17 Inventory\n\nStatus: active\n")
}

// TestCheckClaims repeats the past mistakes of class N26 that a machine can
// decide. Each case fails without its check of claims.go.
func TestCheckClaims(t *testing.T) {
	cases := []struct {
		name, file, text, want string
	}{
		// The parent of 301ac4b4 said eleven above twelve recipes.
		{
			"a count above a longer list", "docs/north-star/contract/provider-repository.md",
			"Its `justfile` has eleven recipes:\n\n- `just a`\n- `just b`\n- `just c`\n- `just d`\n- `just e`\n- `just f`\n- `just g`\n- `just h`\n- `just i`\n- `just j`\n- `just k`\n- `just l`\n\nThen it ends.\n",
			"docs/north-star/contract/provider-repository.md:1: the sentence counts 11 items, but its list holds 12",
		},
		{
			"a count above a shorter numbered list", "docs/qa/README.md",
			"A run has three steps:\n\n1. Build\n2. Test\n",
			"docs/qa/README.md:1: the sentence counts 3 items, but its list holds 2",
		},
		{
			"a count above a loose list", "docs/qa/README.md",
			"It has two parts:\n\n- A\n\n- B\n\n- C\n",
			"docs/qa/README.md:1: the sentence counts 2 items, but its list holds 3",
		},
		{
			"a count after a sentence of one letter", "docs/qa/README.md",
			"A. It has two parts:\n- A\n- B\n- C\n",
			"docs/qa/README.md:1: the sentence counts 2 items, but its list holds 3",
		},
		{
			"a count after a question mark", "docs/qa/README.md",
			"Why two? It has three parts:\n\n- A\n- B\n",
			"docs/qa/README.md:1: the sentence counts 3 items, but its list holds 2",
		},
		{
			"a count after an exclamation mark", "docs/qa/README.md",
			"Watch out! It has three parts:\n\n- A\n- B\n",
			"docs/qa/README.md:1: the sentence counts 3 items, but its list holds 2",
		},
		{
			"a count above a loose list with an indented block", "docs/qa/README.md",
			"It has three stages:\n\n- One\n\n  ```sh\n  echo hi\n\n  - not an item\n  ```\n\n- Two\n",
			"docs/qa/README.md:1: the sentence counts 3 items, but its list holds 2",
		},
		{
			"a count above a list at the end of a file", "docs/qa/README.md",
			"It has two parts:\n- A\n- B\n- C",
			"docs/qa/README.md:1: the sentence counts 2 items, but its list holds 3",
		},
		// The parent of 301ac4b4 waited for M18 in XT-103, after M18 shipped.
		{
			"a wait for a done milestone", "docs/north-star/vision.md",
			"Both wait for the [extension template](../milestones/M18-extension-template.md).\n",
			"docs/north-star/vision.md:1: ../milestones/M18-extension-template.md is done, but the sentence still waits for it",
		},
		{
			"a wait in an item for a done milestone", "docs/backlog/XT-103-view.md",
			"---\nid: XT-103\nprovider: View\nstate: Parked. Later\n---\n\n# XT-103 View\n\n## Demo\n\nIt views.\n\n## Later\n\nBoth wait for the [extension template](../milestones/M18-extension-template.md).\n",
			"docs/backlog/XT-103-view.md:15: ../milestones/M18-extension-template.md is done, but the sentence still waits for it",
		},
		{
			"a wait for a Shipped item", "docs/north-star/vision.md",
			"It waits for [the foundation](../backlog/COR-100-foundation.md).\n",
			"../backlog/COR-100-foundation.md is Shipped, but the sentence still waits for it",
		},
		{
			"a wait for a done card", "docs/north-star/vision.md",
			"The check is upcoming in COR-100-T1.\n",
			"docs/north-star/vision.md:1: COR-100-T1 is done, but the sentence still waits for it",
		},
		{
			"a wait at the end of a sentence", "docs/north-star/vision.md",
			"The check of COR-100-T1 is upcoming. It runs in CI.\n",
			"docs/north-star/vision.md:1: COR-100-T1 is done, but the sentence still waits for it",
		},
		{
			"a wait in an item for its own done card", "docs/backlog/COR-100-foundation.md",
			strings.Replace(foundation, "It builds.\n\n## Cards", "It builds.\n\nIt waits for [the skeleton](#cor-100-t1-skeleton).\n\n## Cards", 1),
			"docs/backlog/COR-100-foundation.md:13: COR-100-T1 is done, but the sentence still waits for it",
		},
		{
			"a wait for the section of a done card", "docs/north-star/vision.md",
			"It waits for [the skeleton](../backlog/COR-100-foundation.md#cor-100-t1-skeleton).\n",
			"docs/north-star/vision.md:1: COR-100-T1 is done, but the sentence still waits for it",
		},
		{
			"a wait for a linked card ID reports once", "docs/north-star/vision.md",
			"It waits for [COR-100-T1](../backlog/COR-100-foundation.md#cor-100-t1-skeleton).\n",
			"docs/north-star/vision.md:1: COR-100-T1 is done, but the sentence still waits for it",
		},
		{
			"a done card marked not yet done", "docs/north-star/vision.md",
			"COR-100-T1 is not yet done.\n",
			"docs/north-star/vision.md:1: COR-100-T1 is done, but the sentence still waits for it",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t, nil)
			claimFixtures(t, root)
			write(t, filepath.Join(root, filepath.FromSlash(tc.file)), tc.text)
			if strings.HasPrefix(tc.file, backlogDir+"/") {
				write(t, filepath.Join(root, backlogDir, "README.md"), "# Backlog\n\n## Queue\n\n")
			}
			var out strings.Builder
			if err := run([]string{"check", root}, &out); err == nil {
				t.Fatalf("check passed:\n%s", tc.text)
			}
			if count := strings.Count(out.String(), tc.want); count != 1 {
				t.Errorf("check reported %q %d times, want 1:\n%s", tc.want, count, out.String())
			}
		})
	}
}

// TestCheckClaimsPasses keeps the claims that hold, and the forms that no
// check of claims.go reads.
func TestCheckClaimsPasses(t *testing.T) {
	root := repository(t, map[string]string{"XT-101-host.md": host})
	claimFixtures(t, root)
	write(t, filepath.Join(root, "docs", "north-star", "await.md"), "# Await\n")
	write(t, filepath.Join(root, "docs", "north-star", "vision.md"), strings.Join([]string{
		// A count that matches, a bound, an ordinal, two counts, and a nested list.
		"It has two parts:",
		"",
		"- One",
		"  - with a nested item",
		"- Two",
		"",
		"A UAT changes at most three files:",
		"",
		"- One file",
		"",
		"It has three loose parts:",
		"",
		"- One",
		"",
		"- Two",
		"",
		"- Three",
		"",
		"A list item can end with a count and a colon:",
		"",
		"- Two steps run:",
		"- One",
		"- Two",
		"- Three",
		"",
		"It has two parts:",
		"",
		"A paragraph follows.",
		"",
		"After the first three lines, finish fails on these forms:",
		"",
		"- A form",
		"",
		"Two owners verify three things:",
		"",
		"- Something",
		"",
		"The steps run in two rounds:",
		"",
		"```sh",
		"- not a list item",
		"echo no list",
		"```",
		"",
		// Loose lists with blank lines before indented paragraphs, nested lists, and fences.
		"It has two parts:",
		"",
		"- Part one",
		"",
		"  More detail about part one.",
		"",
		"- Part two",
		"",
		"It has two sections:",
		"",
		"- Section one",
		"",
		"  - nested A",
		"  - nested B",
		"",
		"- Section two",
		"",
		"It has two stages:",
		"",
		"- Stage one",
		"",
		"  ```sh",
		"  echo hello",
		"",
		"  - inside fence",
		"  ```",
		"",
		"- Stage two",
		"",
		// Indented block before any item cancels an open count.
		"It has two parts:",
		"",
		"  An indented note.",
		"",
		"- A",
		"- B",
		"- C",
		"",
		// Non-list counts: durations, hyphenated compounds, labels, conditionals.
		"After two seconds, the runner checks:",
		"",
		"- exit code",
		"- signal",
		"- stdout",
		"",
		"The two-phase check reports:",
		"",
		"- stale counts",
		"- stale waits",
		"- broken links",
		"",
		"Step two runs:",
		"",
		"- build",
		"- lint",
		"- test",
		"",
		"When two writers share a buffer, the check prints:",
		"",
		"- file path",
		"- line number",
		"- variable name",
		"",
		"The check prints when two writers share a buffer:",
		"",
		"- file path",
		"- line number",
		"- variable name",
		"",
		"It waits two seconds:",
		"",
		"- retry",
		"- warn",
		"- fail",
		"",
		// These waits hold: active milestone, past tense, non-card section,
		// code, and multi-clause sentences with done work outside the wait.
		"It waits for [the inventory](../milestones/M17-inventory.md).",
		"The [template](../milestones/M18-extension-template.md) that both waited for shipped with M18.",
		"A demo waits in [the foundation](../backlog/COR-100-foundation.md#demo).",
		"Write `waits for COR-100-T1` in a command.",
		"[M18](../milestones/M18-extension-template.md) shipped the template, while translations still wait for [M17](../milestones/M17-inventory.md).",
		"COR-100-T1 shipped the skeleton, and localization still waits for XT-101-T1.",
		"After COR-100-T1 landed, the runner waits for the child process to exit.",
		"COR-100-T1 shipped the skeleton; XT-101-T1 is not yet done.",
		"The runner waits for the child after COR-100-T1 landed.",
		"It waits for a check that COR-100-T1 added.",
		"COR-100-T1 shipped a check that is upcoming in XT-101-T1.",
		"It waits for [follow-up to COR-100-T1](../milestones/M17-inventory.md).",
		"Read COR-100-T1 and [the guide](await.md)",
		"Read [the guide](await.md) about COR-100-T1.",
		"",
		"",
	}, "\n"))
	// A count at the end of a file has no list.
	write(t, filepath.Join(root, "docs", "north-star", "end.md"), "It has two parts:")
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err != nil {
		t.Fatalf("check failed: %v\n%s", err, out.String())
	}
}
