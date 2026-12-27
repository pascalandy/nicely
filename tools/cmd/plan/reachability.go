package main

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

type startupEntry struct {
	path   string
	bytes  int
	tokens int
}

// checkReachability verifies that active docs stay linked from their hubs.
func checkReachability(root string) ([]string, error) {
	zones := []struct {
		name      string
		seeds     []string
		dir       string
		recursive bool
		skipDirs  []string
	}{
		// The folders below these four have hubs of their own. checkLayout guards the root of docs/.
		{"tutorials", []string{"README.md", userDocsMap}, "docs/tutorial", false, nil},
		{"how-to guides", []string{"README.md", userDocsMap}, "docs/how-to", false, nil},
		{"reference docs", []string{"README.md", userDocsMap}, "docs/reference", false, nil},
		{"explanation docs", []string{"README.md", userDocsMap}, "docs/explanation", false, nil},
		{"contract docs", []string{"docs/reference/contract.md"}, "docs/reference/contract", true, nil},
		{"verify features", []string{".agents/skills/verify-nicely/features/README.md"}, ".agents/skills/verify-nicely/features", true, nil},
		{"transcript docs", []string{"providers/transcript/spec.md"}, "providers/transcript", true, []string{"testdata", "skill"}},
	}
	var problems []string
	for _, z := range zones {
		if !anyFileExists(root, z.seeds) {
			continue
		}
		orphans, err := unreachableFiles(root, z.seeds, z.dir, z.recursive, z.skipDirs)
		if err != nil {
			return nil, err
		}
		for _, o := range orphans {
			problems = append(problems, fmt.Sprintf("%s: unreachable from %s (%s)", o, strings.Join(z.seeds, ", "), z.name))
		}
	}
	return problems, nil
}

// unreachableFiles walks relative Markdown links from seeds and reports orphans.
func unreachableFiles(root string, seeds []string, dir string, recursive bool, skipDirs []string) ([]string, error) {
	targetDir := filepath.Join(root, filepath.FromSlash(dir))
	if _, err := os.Stat(targetDir); os.IsNotExist(err) {
		return nil, nil
	}
	var targets []string
	err := filepath.WalkDir(targetDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == dir {
				return nil
			}
			if !recursive || strings.HasPrefix(d.Name(), ".") || slices.Contains(skipDirs, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(rel, ".md") {
			targets = append(targets, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var queue []string
	for _, s := range seeds {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(s))); err == nil {
			seen[s] = true
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(cur)))
		if err != nil {
			continue
		}
		for _, l := range links(string(data)) {
			if strings.Contains(l.target, "://") || strings.HasPrefix(l.target, "mailto:") {
				continue
			}
			name, _, _ := strings.Cut(l.target, "#")
			if name == "" {
				continue
			}
			next := path.Clean(path.Join(path.Dir(cur), name))
			if strings.HasSuffix(next, ".md") && !seen[next] {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(next))); err == nil {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
	}
	var orphans []string
	for _, t := range targets {
		if !seen[t] {
			orphans = append(orphans, t)
		}
	}
	slices.Sort(orphans)
	return orphans, nil
}

// startupReadingSet collects AGENTS.md, RULES.md, and Every session files.
func startupReadingSet(root string) ([]startupEntry, int, error) {
	data, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if os.IsNotExist(err) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	paths := []string{"AGENTS.md"}
	if _, err := os.Stat(filepath.Join(root, "RULES.md")); err == nil {
		paths = append(paths, "RULES.md")
	}
	var header []string
	reader := markdown.NewReader(string(data))
	for line := range strings.Lines(string(data)) {
		if reader.Next(line).Kind != markdown.Prose {
			header = nil
			continue
		}
		cells, isHeader := tableRow(line, &header)
		if cells == nil || isHeader {
			continue
		}
		fileCol := slices.Index(header, "File")
		whenCol := slices.Index(header, "Read when")
		if fileCol < 0 || whenCol < 0 || fileCol >= len(cells) || whenCol >= len(cells) {
			continue
		}
		if cells[whenCol] != "Every session" {
			continue
		}
		for _, l := range links(cells[fileCol]) {
			name, _, _ := strings.Cut(l.target, "#")
			if name != "" {
				rel := path.Clean(name)
				if !slices.Contains(paths, rel) {
					paths = append(paths, rel)
				}
			}
		}
	}
	var entries []startupEntry
	total := 0
	for _, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return nil, 0, err
		}
		tok := (len(raw) + 3) / 4
		entries = append(entries, startupEntry{path: rel, bytes: len(raw), tokens: tok})
		total += tok
	}
	return entries, total, nil
}

// checkStartupBudget caps total tokens across mandatory agent startup files.
func checkStartupBudget(root string) ([]string, error) {
	_, total, err := startupReadingSet(root)
	if err != nil {
		return nil, err
	}
	if total > startupTokenBudget {
		return []string{fmt.Sprintf("AGENTS.md: mandatory startup reading totals %d tokens, more than %d", total, startupTokenBudget)}, nil
	}
	return nil, nil
}

func anyFileExists(root string, rels []string) bool {
	for _, r := range rels {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(r))); err == nil {
			return true
		}
	}
	return false
}
