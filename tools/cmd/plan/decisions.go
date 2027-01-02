package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

// checkDecisions reports a decision file whose name, title, or number breaks
// the rules of decisions/INDEX.md, or that has no row in that index.
func checkDecisions(root string) []string {
	entries, err := os.ReadDir(filepath.Join(root, decisionDir))
	if err != nil {
		return nil
	}
	index, _ := os.ReadFile(filepath.Join(root, decisionDir, "INDEX.md"))
	var problems []string
	seen := map[string]string{}
	for _, e := range entries {
		if !e.IsDir() && e.Name() == "INDEX.md" {
			continue
		}
		where := decisionDir + "/" + e.Name()
		match := decisionName.FindStringSubmatch(e.Name())
		if e.IsDir() || match == nil {
			problems = append(problems, where+": the file name must look like D001-short-title.md")
			continue
		}
		id := match[1]
		if other, taken := seen[id]; taken {
			problems = append(problems, fmt.Sprintf("%s: %s uses the same number", where, other))
		}
		seen[id] = e.Name()
		data, err := os.ReadFile(filepath.Join(root, decisionDir, e.Name()))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
			continue
		}
		problems = append(problems, decisionProblems(where, id, string(data))...)
		if !strings.Contains(string(index), "]("+e.Name()+")") {
			problems = append(problems, fmt.Sprintf("%s: the decision needs a row in %s/INDEX.md", where, decisionDir))
		}
	}
	return problems
}

// Read headings from the same Markdown parse as the link checker, so examples cannot supply a section.
func decisionProblems(where, id, source string) []string {
	var problems []string
	header, body, ok := strings.Cut(source, "\n---\n")
	if !ok || (header != "---\nstatus: accepted" && header != "---\nstatus: superseded") {
		problems = append(problems, where+": missing or unknown status, use accepted or superseded in frontmatter")
	}
	if !strings.HasPrefix(strings.TrimSpace(body), "# "+id+" ") {
		problems = append(problems, fmt.Sprintf("%s: the title must be \"# %s <title>\"", where, id))
	}
	sections := map[string]bool{}
	for line := range markdown.Lines(pageDocument(source)) {
		if line.Level == 2 {
			sections[line.Title] = true
		}
	}
	for _, name := range []string{"Context", "Decision", "Consequences"} {
		if !sections[name] {
			problems = append(problems, where+": missing ## "+name)
		}
	}
	return problems
}
