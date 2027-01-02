package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckDecisions(t *testing.T) {
	const header = "---\nstatus: accepted\n---\n\n"
	const sections = "\n## Context\n\nNeed\n\n## Decision\n\nChoice\n\n## Consequences\n\nCost\n"
	const second = header + "# D002 Second\n" + sections
	index := "# Decisions\n\n| Decision | Title |\n|---|---|\n| [D001](D001-first.md) | First |\n"
	cases := []struct {
		name, file, text, want string
	}{
		{"no row in the index", "D002-second.md", second, "D002-second.md: the decision needs a row"},
		{"title of another number", "D002-second.md", header + "# D009 Second\n" + sections, "D002-second.md: the title must be \"# D002 <title>\""},
		{"number taken twice", "D001-again.md", header + "# D001 Again\n" + sections, "uses the same number"},
		{"extra leading zero", "D0001-x.md", header + "# D0001 X\n" + sections, "D0001-x.md: the file name must look like D001-short-title.md"},
		{"invalid status", "D002-second.md", strings.Replace(second, "accepted", "draft", 1), "unknown status"},
		{"example hides section", "D002-second.md", header + "# D002 Second\n```\n" + sections + "```\n", "missing ## Consequences"},
		{"bad file name", "D2-second.md", "# D2 Second\n", "D2-second.md: the file name must look like D001-short-title.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t)
			dir := filepath.Join(root, decisionDir)
			rows := index
			if tc.file == "D0001-x.md" {
				rows += "| [D0001](D0001-x.md) | X |\n"
			}
			write(t, filepath.Join(dir, "INDEX.md"), rows)
			write(t, filepath.Join(dir, "D001-first.md"), header+"# D001 First\n"+sections)
			write(t, filepath.Join(dir, tc.file), tc.text)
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

func TestDecisionNumbersBeyondThreeDigits(t *testing.T) {
	for _, name := range []string{"D1000-next.md", "D10000-later.md"} {
		if !decisionName.MatchString(name) {
			t.Errorf("rejected valid decision name %q", name)
		}
	}
}
