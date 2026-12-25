package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// parseProviderTable reads the First-party providers table from docs/reference/providers.md.
func parseProviderTable(text string) map[string]providerEntry {
	var header []string
	var f fence
	inSection := false
	var out map[string]providerEntry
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
		out[slug] = providerEntry{
			slug:                slug,
			kind:                cellCodes(cells[ki])[0],
			requiredPrograms:    parseProgramCell(cells[ri]),
			conditionalPrograms: parseProgramCell(cells[ci]),
			keys:                parseKeyCell(cells[yi]),
		}
	}
	return out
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
