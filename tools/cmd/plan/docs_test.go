package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDocs(t *testing.T) {
	cases := []struct {
		name, file, text, want string
	}{
		{"prose in milestone README", "docs/milestones/README.md", "It\u2019s current.\n", "the prose holds \u2019"},
		{"missing file", "docs/explanation/vision.md", "See [the spec](spec.md).\n", "docs/explanation/vision.md:1: the link spec.md points to a missing file"},
		{"missing file in ideas", "docs/reference/ideas.md", "See [the spec](spec.md).\n", "docs/reference/ideas.md:1: the link spec.md points to a missing file"},
		{"missing heading", "AGENTS.md", "# AGENTS.md\n\n## Code\n\nSee [Rules](#rules).\n", "AGENTS.md:5: the link #rules points to a missing heading"},
		{"missing heading in another file", "providers/skill/spec.md", "[Code](../../AGENTS.md#rules)\n", "providers/skill/spec.md:1: the link ../../AGENTS.md#rules points to a missing heading"},
		{"link text in a code span", "README.md", "See [`ncly`](gone.md).\n", "README.md:1: the link gone.md points to a missing file"},
		{"missing file in a skill of the agents", ".agents/skills/release-nicely/SKILL.md", "See [D043](gone.md).\n", ".agents/skills/release-nicely/SKILL.md:1: the link gone.md points to a missing file"},
		{"missing file in the rules of the scenarios", "testdata/script/README.md", "See [the spec](spec.md).\n", "testdata/script/README.md:1: the link spec.md points to a missing file"},
		{"missing file in the rules of a provider's scenarios", "providers/agent/testdata/script/README.md", "See [the spec](spec.md).\n", "providers/agent/testdata/script/README.md:1: the link spec.md points to a missing file"},
		{"missing file in plan", "plan/01-project.md", "See [business case](missing.md).\n", "plan/01-project.md:1: the link missing.md points to a missing file"},
		{"missing heading in plan", "plan/01-project.md", "See [Rules](../AGENTS.md#rules).\n", "plan/01-project.md:1: the link ../AGENTS.md#rules points to a missing heading"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t)
			write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
			write(t, filepath.Join(root, filepath.FromSlash(tc.file)), tc.text)
			var out strings.Builder
			if err := run([]string{"check", root}, &out); err == nil {
				t.Fatalf("check passed:\n%s", tc.text)
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("check lacks %q:\n%s", tc.want, out.String())
			}
		})
	}
}

func TestCheckDocsReportsAnUnreadableFile(t *testing.T) {
	root := repository(t)
	if err := os.Symlink("gone.md", filepath.Join(root, "dangling.md")); err != nil {
		t.Skip("no symlinks:", err)
	}
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err == nil {
		t.Fatal("check passed a dangling link")
	}
	if !strings.Contains(out.String(), "dangling.md: open") {
		t.Errorf("check lacks the unreadable file:\n%s", out.String())
	}
}

func TestCheckDocsPasses(t *testing.T) {
	root := repository(t)
	write(t, filepath.Join(root, "AGENTS.md"), "# AGENTS.md\n\n## Code\n")
	write(t, filepath.Join(root, "docs", "explanation", "vision.md"), "[Code](../../AGENTS.md#code), [site](https://example.com)\n\n```\n[example](gone.md)\n```\n")
	write(t, filepath.Join(root, "docs", "archived", "chat.md"), "[old](gone.md)\n")
	write(t, filepath.Join(root, "providers", "markdown", "testdata", "broken.md"), "[old](gone.md)\n")
	write(t, filepath.Join(root, "docs", "explanation", "code.md"), "Write `[a](gone.md)` for a link.\n\n- A list\n\n  ~~~\n  [example](gone.md)\n  ~~~\n")
	write(t, filepath.Join(root, ".github", "notes.md"), "[old](gone.md)\n")
	write(t, filepath.Join(root, "testdata", "script", "broken.md"), "[old](gone.md)\n")
	opaque := filepath.Join(root, "testdata", "opaque")
	if err := os.Mkdir(opaque, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(opaque, 0o700) })
	write(t, filepath.Join(root, "docs", "explanation", "nested.md"), "# Demo\n\n````markdown\n```\n````\n\n## Target\n\n[Target](#target)\n")
	write(t, filepath.Join(root, "docs", "explanation", "indented.md"), "# Indented\n\n    ~~~\n\n## Tilde\n\nText.\n\n    ```\n\n## Backtick\n")
	write(t, filepath.Join(root, "docs", "explanation", "links.md"), "[Tilde](indented.md#tilde), [Backtick](indented.md#backtick)\n")
	// Rolling-wave plans under plan/ receive link checks only.
	write(t, filepath.Join(root, "plan", "00-business-case.md"), "[AGENTS](../AGENTS.md#code)\n\nIt\u2019s \u2014 code `PLAN_ONLY`.\n")
	var out strings.Builder
	if err := run([]string{"check", root}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
