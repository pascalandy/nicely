package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	providersDoc       = "docs/providers.md"
	commandsDoc        = "docs/commands.md"
	startupTokenBudget = 8200
)

type providerEntry struct {
	slug, kind string
}

// checkDocTruth enforces parity, reachability, and the startup budget.
func checkDocTruth(root string) ([]string, error) {
	var problems []string
	for _, fn := range []func(string) ([]string, error){
		checkProviderParity,
		checkBundledSkillParity,
		checkReachability,
		checkStartupBudget,
	} {
		p, err := fn(root)
		if err != nil {
			return nil, err
		}
		problems = append(problems, p...)
	}
	return problems, nil
}

// discoverProviders reads every in-repo provider manifest and kind.
func discoverProviders(root string) ([]providerEntry, error) {
	matches, err := filepath.Glob(filepath.Join(root, "providers", "*", "manifest.toml"))
	if err != nil {
		return nil, err
	}
	var entries []providerEntry
	for _, mpath := range matches {
		data, err := os.ReadFile(mpath)
		if err != nil {
			return nil, err
		}
		var mf struct {
			Domain string `toml:"domain"`
		}
		if err := toml.Unmarshal(data, &mf); err != nil {
			return nil, fmt.Errorf("%s: %w", mpath, err)
		}
		dir := filepath.Dir(mpath)
		slug := mf.Domain
		if slug == "" {
			slug = filepath.Base(dir)
		}
		cmds, err := filepath.Glob(filepath.Join(dir, "cmd", "ncly-*"))
		if err != nil {
			return nil, err
		}
		kind := "bundled"
		if len(cmds) > 0 {
			kind = "external"
		}
		entries = append(entries, providerEntry{slug: slug, kind: kind})
	}
	slices.SortFunc(entries, func(a, b providerEntry) int { return strings.Compare(a.slug, b.slug) })
	return entries, nil
}

// checkProviderParity compares providers/*/manifest.toml with docs/providers.md.
func checkProviderParity(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(providersDoc)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	actual, err := discoverProviders(root)
	if err != nil {
		return nil, err
	}
	documented := parseSectionTable(string(data), "First-party providers", "Provider", "Kind")
	if documented == nil {
		return []string{providersDoc + ": missing First-party providers table with Provider and Kind columns"}, nil
	}
	var problems []string
	actualMap := map[string]string{}
	for _, e := range actual {
		actualMap[e.slug] = e.kind
		kind, ok := documented[e.slug]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: missing provider %q from providers/%s/manifest.toml", providersDoc, e.slug, e.slug))
		case kind != e.kind:
			problems = append(problems, fmt.Sprintf("%s: provider %q has kind %q, want %q", providersDoc, e.slug, kind, e.kind))
		}
	}
	for _, slug := range sortedKeys(documented) {
		if _, ok := actualMap[slug]; !ok {
			problems = append(problems, fmt.Sprintf("%s: lists provider %q with no manifest in providers/", providersDoc, slug))
		}
	}
	return problems, nil
}

// discoverBundledSkills returns the bundled skill folders in providers/skill/.
func discoverBundledSkills(root string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(root, "providers", "skill", "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range matches {
		names = append(names, filepath.Base(filepath.Dir(p)))
	}
	slices.Sort(names)
	return names, nil
}

// checkBundledSkillParity compares providers/skill/*/SKILL.md with docs/commands.md.
func checkBundledSkillParity(root string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(commandsDoc)))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	actual, err := discoverBundledSkills(root)
	if err != nil || len(actual) == 0 {
		return nil, err
	}
	documented := parseSectionTable(string(data), "Bundled skills", "Skill", "")
	if documented == nil {
		return []string{commandsDoc + ": missing Bundled skills table with a Skill column"}, nil
	}
	var problems []string
	actualSet := map[string]bool{}
	for _, name := range actual {
		actualSet[name] = true
		if _, ok := documented[name]; !ok {
			problems = append(problems, fmt.Sprintf("%s: missing bundled skill %q from providers/skill/%s/SKILL.md", commandsDoc, name, name))
		}
	}
	for _, name := range sortedKeys(documented) {
		if !actualSet[name] {
			problems = append(problems, fmt.Sprintf("%s: lists bundled skill %q with no providers/skill/%s/SKILL.md", commandsDoc, name, name))
		}
	}
	return problems, nil
}

// parseSectionTable maps keyCol to valCol inside one Markdown H2 section.
func parseSectionTable(text, heading, keyCol, valCol string) map[string]string {
	var header []string
	var f fence
	inSection := false
	var out map[string]string
	for line := range strings.Lines(text) {
		if f.in(line) {
			header = nil
			continue
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			inSection = strings.TrimSpace(strings.TrimPrefix(trimmed, "## ")) == heading
			header = nil
			continue
		}
		if !inSection {
			continue
		}
		cells, isHeader := tableRow(line, &header)
		if cells == nil || isHeader {
			continue
		}
		ki := slices.Index(header, keyCol)
		vi := -1
		if valCol != "" {
			vi = slices.Index(header, valCol)
		}
		if ki < 0 || ki >= len(cells) || (valCol != "" && (vi < 0 || vi >= len(cells))) {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		key := cellCodes(cells[ki])[0]
		val := ""
		if vi >= 0 {
			val = cellCodes(cells[vi])[0]
		}
		out[key] = val
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
