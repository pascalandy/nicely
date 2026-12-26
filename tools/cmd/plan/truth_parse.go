package main

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// readProviderPages reads the First-party providers tables of providersDoc and
// of each page in providerPagesDir. It reports a provider with a second row and a
// page that providersDoc does not link to. It also reports an entry of the
// folder that is no page, because it cannot read the rows there.
// The map is nil when no page has a table.
func readProviderPages(root string) (map[string]providerEntry, []string, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(providerPagesDir)))
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	names := []string{providersDoc}
	var problems, linked []string
	for _, e := range entries {
		name := providerPagesDir + "/" + e.Name()
		if !e.Type().IsRegular() || path.Ext(name) != ".md" {
			problems = append(problems, name+": keep only .md pages in "+providerPagesDir)
			continue
		}
		names = append(names, name)
	}
	var all map[string]providerEntry
	for _, page := range names {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(page)))
		if err != nil {
			return nil, nil, err
		}
		if page == providersDoc {
			for _, l := range links(string(data)) {
				if strings.Contains(l.target, "://") || strings.HasPrefix(l.target, "mailto:") {
					continue
				}
				target, _, _ := strings.Cut(l.target, "#")
				linked = append(linked, path.Join(path.Dir(page), target))
			}
		} else if !slices.Contains(linked, page) {
			problems = append(problems, fmt.Sprintf("%s: %s does not link to this page", page, providersDoc))
		}
		rows, twice := parseProviderTable(string(data))
		for _, slug := range twice {
			problems = append(problems, fmt.Sprintf("%s: lists provider %q twice", page, slug))
		}
		if rows != nil && all == nil {
			all = map[string]providerEntry{}
		}
		for _, slug := range sortedKeys(rows) {
			if first, ok := all[slug]; ok {
				problems = append(problems, fmt.Sprintf("%s: lists provider %q, as %s does", page, slug, first.page))
				continue
			}
			row := rows[slug]
			row.page = page
			all[slug] = row
		}
	}
	return all, problems, nil
}

// parseProviderTable reads the First-party providers table of one page, and
// names each provider that has a second row there.
func parseProviderTable(text string) (map[string]providerEntry, []string) {
	var header []string
	var f fence
	inSection := false
	var out map[string]providerEntry
	var twice []string
	for line := range strings.Lines(text) {
		if f.in(line) {
			header = nil
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			inSection = strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")) == "First-party providers"
			header = nil
			continue
		}
		if !inSection {
			continue
		}
		cells, isHeader := tableRow(line, &header)
		if cells == nil {
			continue
		}
		pi := slices.Index(header, "Provider")
		ki := slices.Index(header, "Kind")
		ri := slices.Index(header, "Required programs")
		ci := slices.Index(header, "Conditional programs")
		yi := slices.Index(header, "Keys")
		if pi < 0 || ki < 0 || ri < 0 || ci < 0 || yi < 0 {
			continue
		}
		if isHeader {
			if out == nil {
				out = map[string]providerEntry{}
			}
			continue
		}
		if max(pi, ki, ri, ci, yi) >= len(cells) {
			continue
		}
		slug := cellCodes(cells[pi])[0]
		if _, ok := out[slug]; ok {
			twice = append(twice, slug)
		}
		out[slug] = providerEntry{
			slug:                slug,
			kind:                cellCodes(cells[ki])[0],
			requiredPrograms:    parseProgramCell(cells[ri]),
			conditionalPrograms: parseProgramCell(cells[ci]),
			keys:                parseKeyCell(cells[yi]),
		}
	}
	return out, twice
}

// parseSkillTable reads the Bundled skills table from docs/reference/commands.md.
func parseSkillTable(text string) map[string]bool {
	var header []string
	var f fence
	inSection := false
	var out map[string]bool
	for line := range strings.Lines(text) {
		if f.in(line) {
			header = nil
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			inSection = strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")) == "Bundled skills"
			header = nil
			continue
		}
		if !inSection {
			continue
		}
		cells, isHeader := tableRow(line, &header)
		if cells == nil {
			continue
		}
		si := slices.Index(header, "Skill")
		if si < 0 {
			continue
		}
		if isHeader {
			if out == nil {
				out = map[string]bool{}
			}
			continue
		}
		if si >= len(cells) {
			continue
		}
		out[cellCodes(cells[si])[0]] = true
	}
	return out
}

func unwrapCodeSpan(part string) string {
	part = strings.TrimSpace(part)
	if len(part) >= 2 && part[0] == '`' && part[len(part)-1] == '`' && !strings.Contains(part[1:len(part)-1], "`") {
		return strings.TrimSpace(part[1 : len(part)-1])
	}
	return part
}

func parseProgramCell(cell string) []string {
	if strings.EqualFold(strings.TrimSpace(cell), "none") {
		return nil
	}
	var names []string
	for part := range strings.SplitSeq(cell, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		names = append(names, unwrapCodeSpan(part))
	}
	slices.Sort(names)
	return names
}

func parseKeyCell(cell string) []string {
	if strings.EqualFold(strings.TrimSpace(cell), "none") {
		return nil
	}
	var keys []string
	for part := range strings.SplitSeq(cell, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		opt := false
		if strings.HasSuffix(strings.ToLower(part), "(optional)") {
			opt = true
			part = strings.TrimSpace(part[:len(part)-len("(optional)")])
		}
		name := unwrapCodeSpan(part)
		if opt {
			name += " (optional)"
		}
		keys = append(keys, name)
	}
	slices.Sort(keys)
	return keys
}

func fileExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
