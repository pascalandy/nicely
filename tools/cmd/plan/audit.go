package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type zoneStats struct {
	name   string
	files  int
	lines  int
	tokens int
}

// runAudit prints a read-only documentation health report for root.
func runAudit(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: plan audit <repository root>")
	}
	root := args[0]
	zones, total, err := inventoryZones(root)
	if err != nil {
		return err
	}
	startup, startupTokens, err := startupReadingSet(root)
	if err != nil {
		return err
	}
	providers, err := discoverProviders(root)
	if err != nil {
		return err
	}
	skills, err := discoverBundledSkills(root)
	if err != nil {
		return err
	}
	indexes, problems, err := checkAll(root)
	if err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("Markdown inventory (excluding testdata)\n")
	rows := [][]string{{"Zone", "Files", "Lines", "Tokens"}}
	for _, z := range zones {
		rows = append(rows, []string{z.name, fmt.Sprintf("%d", z.files), fmt.Sprintf("%d", z.lines), fmt.Sprintf("%d", z.tokens)})
	}
	rows = append(rows, []string{"TOTAL", fmt.Sprintf("%d", total.files), fmt.Sprintf("%d", total.lines), fmt.Sprintf("%d", total.tokens)})
	b.WriteString(table("", rows))

	fmt.Fprintf(&b, "\nAgent startup reading (%d / %d tokens)\n", startupTokens, startupTokenBudget)
	srows := [][]string{{"File", "Bytes", "Tokens"}}
	for _, s := range startup {
		srows = append(srows, []string{s.path, fmt.Sprintf("%d", s.bytes), fmt.Sprintf("%d", s.tokens)})
	}
	b.WriteString(table("", srows))

	tested, expected, distilled := countDistilledJobs(root)
	b.WriteString("\nDoc-truth summary\n")
	fmt.Fprintf(&b, "  First-party providers: %d (%d distilled; %d/%d jobs tested in progress.toml)\n", len(providers), distilled, tested, expected)
	fmt.Fprintf(&b, "  Bundled skills:        %d\n", len(skills))
	if len(problems) == 0 {
		b.WriteString("  Doc checks:            PASS\n")
	} else {
		fmt.Fprintf(&b, "  Doc checks:            FAIL (%d problems)\n", len(problems))
		for _, p := range problems {
			b.WriteString("    - " + p + "\n")
		}
	}
	if len(indexes) > 0 {
		ruleStatus(&b, indexes)
	}
	if _, err := io.WriteString(out, b.String()); err != nil {
		return err
	}
	if len(problems) > 0 {
		return fmt.Errorf("%d problems in the docs; fix them as each line says", len(problems))
	}
	return nil
}

func inventoryZones(root string) ([]zoneStats, zoneStats, error) {
	order := []string{"root", "docs", "tutorial", "how-to", "reference", "explanation", "glossary", "tool-graph", "qa", "providers", "repo-skills", "plan", "milestones", "archived", "template", "other"}
	byZone := map[string]*zoneStats{}
	for _, name := range order {
		byZone[name] = &zoneStats{name: name}
	}
	var total zoneStats
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			hidden := strings.HasPrefix(d.Name(), ".") && !slices.Contains([]string{".agents", "template/.agents"}, rel)
			if rel != "." && (hidden || slices.Contains(skippedNames, d.Name())) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".md") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		lines := strings.Count(string(data), "\n")
		tok := (len(data) + 3) / 4
		z := byZone[classifyZone(rel)]
		z.files++
		z.lines += lines
		z.tokens += tok
		total.files++
		total.lines += lines
		total.tokens += tok
		return nil
	})
	if err != nil {
		return nil, total, err
	}
	var list []zoneStats
	for _, name := range order {
		if byZone[name].files > 0 {
			list = append(list, *byZone[name])
		}
	}
	return list, total, nil
}

func classifyZone(rel string) string {
	switch {
	case !strings.Contains(rel, "/"):
		return "root"
	case strings.HasPrefix(rel, "docs/tutorial/"):
		return "tutorial"
	case strings.HasPrefix(rel, "docs/how-to/"):
		return "how-to"
	case strings.HasPrefix(rel, "docs/reference/"):
		return "reference"
	case strings.HasPrefix(rel, "docs/explanation/"):
		return "explanation"
	case strings.HasPrefix(rel, "docs/glossary/"):
		return "glossary"
	case strings.HasPrefix(rel, "docs/milestones/"):
		return "milestones"
	case strings.HasPrefix(rel, "docs/archived/"):
		return "archived"
	case strings.HasPrefix(rel, "docs/tool-graph/"):
		return "tool-graph"
	case strings.HasPrefix(rel, "docs/qa/"):
		return "qa"
	case strings.HasPrefix(rel, "docs/"):
		return "docs"
	case strings.HasPrefix(rel, "providers/"):
		return "providers"
	case strings.HasPrefix(rel, ".agents/") || strings.HasPrefix(rel, "skills/"):
		return "repo-skills"
	case strings.HasPrefix(rel, "plan/"):
		return "plan"
	case strings.HasPrefix(rel, "template/"):
		return "template"
	default:
		return "other"
	}
}

func countDistilledJobs(root string) (tested, expected, providers int) {
	matches, err := filepath.Glob(filepath.Join(root, "providers", "*", "progress.toml"))
	if err != nil {
		return 0, 0, 0
	}
	for _, p := range matches {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc struct {
			Jobs []struct {
				Status string `toml:"status"`
			} `toml:"jobs"`
		}
		if toml.Unmarshal(data, &doc) != nil {
			continue
		}
		providers++
		for _, j := range doc.Jobs {
			if j.Status == "out-of-scope" {
				continue
			}
			expected++
			if j.Status == "tested" {
				tested++
			}
		}
	}
	return tested, expected, providers
}
