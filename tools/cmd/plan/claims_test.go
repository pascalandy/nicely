package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// claimFixtures writes a done milestone, an active one, and AGENTS.md into root.
func claimFixtures(t *testing.T, root string) {
	t.Helper()
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
	write(t, filepath.Join(root, milestoneDir, "M18-extension-template.md"), "# M18 Extension template\n\nStatus: done\nVersion: v0.18.0\n")
	write(t, filepath.Join(root, milestoneDir, "M17-inventory.md"), "# M17 Inventory\n\nStatus: active\n")
}

// TestCheckClaims verifies list counts and stale waits on done milestones.
func TestCheckClaims(t *testing.T) {
	cases := []struct {
		name, file, text, want string
	}{
		{
			"a count above a longer list", "docs/reference/contract/provider-repository.md",
			"Its `justfile` has eleven recipes:\n\n- `just a`\n- `just b`\n- `just c`\n- `just d`\n- `just e`\n- `just f`\n- `just g`\n- `just h`\n- `just i`\n- `just j`\n- `just k`\n- `just l`\n\nThen it ends.\n",
			"docs/reference/contract/provider-repository.md:1: the sentence counts 11 items, but its list holds 12",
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
		{
			"a wait for a done milestone", "docs/north-star/2-vision.md",
			"Both wait for the [extension template](../milestones/M18-extension-template.md).\n",
			"docs/north-star/2-vision.md:1: ../milestones/M18-extension-template.md is done, but the sentence still waits for it",
		},
		{
			"a done milestone marked upcoming", "docs/north-star/2-vision.md",
			"The [extension template](../milestones/M18-extension-template.md) is upcoming.\n",
			"docs/north-star/2-vision.md:1: ../milestones/M18-extension-template.md is done, but the sentence still waits for it",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t)
			claimFixtures(t, root)
			write(t, filepath.Join(root, filepath.FromSlash(tc.file)), tc.text)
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

// TestCheckClaimsPasses keeps valid counts and non-stale wait sentences green.
func TestCheckClaimsPasses(t *testing.T) {
	root := repository(t)
	claimFixtures(t, root)
	write(t, filepath.Join(root, "docs", "north-star", "await.md"), "# Await\n")
	write(t, filepath.Join(root, "docs", "north-star", "2-vision.md"), strings.Join([]string{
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
		"After the first three lines, finish fails on these forms:",
		"",
		"- A form",
		"",
		"The steps run in two rounds:",
		"",
		"```sh",
		"- not a list item",
		"echo no list",
		"```",
		"",
		"After two seconds, the runner checks:",
		"",
		"- exit code",
		"- signal",
		"- stdout",
		"",
		"It waits for [the inventory](../milestones/M17-inventory.md).",
		"The [template](../milestones/M18-extension-template.md) that both waited for shipped with M18.",
		"[M18](../milestones/M18-extension-template.md) shipped the template, while translations still wait for [M17](../milestones/M17-inventory.md).",
		"",
	}, "\n"))
	write(t, filepath.Join(root, "docs", "north-star", "end.md"), "It has two parts:")
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err != nil {
		t.Fatalf("check failed: %v\n%s", err, out.String())
	}
}
