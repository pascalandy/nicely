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
	providersDoc       = "docs/reference/providers.md"
	providerPagesDir   = "docs/reference/providers"
	commandsDoc        = "docs/reference/commands.md"
	userDocsMap        = "docs/INDEX.md"
	startupTokenBudget = 4000
)

type providerEntry struct {
	slug                string
	kind                string
	requiredPrograms    []string
	conditionalPrograms []string
	keys                []string
	page                string // the page that documents it
}

// checkDocTruth enforces parity, layout, reachability, the startup budget, and
// translations.
func checkDocTruth(root string) ([]string, error) {
	var problems []string
	for _, fn := range []func(string) ([]string, error){
		checkProviderParity,
		checkBundledSkillParity,
		checkLayout,
		checkReachability,
		checkStartupBudget,
		checkTranslations,
	} {
		p, err := fn(root)
		if err != nil {
			return nil, err
		}
		problems = append(problems, p...)
	}
	return problems, nil
}

// discoverProviders reads each in-repo provider manifest, kind, programs, and keys.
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
			Domain   string `toml:"domain"`
			Programs map[string]struct {
				Conditional bool `toml:"conditional"`
			} `toml:"programs"`
			Keys map[string]struct {
				Optional bool `toml:"optional"`
			} `toml:"keys"`
			Commands []struct {
				Requires struct {
					Keys []string `toml:"keys"`
				} `toml:"requires"`
			} `toml:"commands"`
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
		var reqProgs, condProgs []string
		for name, p := range mf.Programs {
			if p.Conditional {
				condProgs = append(condProgs, name)
			} else {
				reqProgs = append(reqProgs, name)
			}
		}
		slices.Sort(reqProgs)
		slices.Sort(condProgs)
		keyOpt := map[string]bool{}
		for name, k := range mf.Keys {
			keyOpt[name] = k.Optional
		}
		for _, cmd := range mf.Commands {
			for _, name := range cmd.Requires.Keys {
				if _, ok := keyOpt[name]; !ok {
					keyOpt[name] = false
				}
			}
		}
		var keys []string
		for name, opt := range keyOpt {
			if opt {
				keys = append(keys, name+" (optional)")
			} else {
				keys = append(keys, name)
			}
		}
		slices.Sort(keys)
		entries = append(entries, providerEntry{
			slug:                slug,
			kind:                kind,
			requiredPrograms:    reqProgs,
			conditionalPrograms: condProgs,
			keys:                keys,
		})
	}
	slices.SortFunc(entries, func(a, b providerEntry) int { return strings.Compare(a.slug, b.slug) })
	return entries, nil
}

// checkProviderParity compares providers/*/manifest.toml with the tables of
// docs/reference/providers.md and of the pages in docs/reference/providers/.
// Each provider has one row, on one page.
func checkProviderParity(root string) ([]string, error) {
	actual, err := discoverProviders(root)
	if err != nil {
		return nil, err
	}
	if !fileExists(root, providersDoc) {
		if len(actual) > 0 || fileExists(root, userDocsMap) {
			return []string{providersDoc + ": missing first-party provider reference"}, nil
		}
		return nil, nil
	}
	documented, problems, err := readProviderPages(root)
	if err != nil {
		return nil, err
	}
	if documented == nil {
		return append(problems, providersDoc+": missing First-party providers table with Provider, Kind, Required programs, Conditional programs, and Keys columns"), nil
	}
	actualMap := map[string]providerEntry{}
	for _, e := range actual {
		actualMap[e.slug] = e
		doc, ok := documented[e.slug]
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: missing provider %q from providers/%s/manifest.toml", providersDoc, e.slug, e.slug))
			continue
		}
		if doc.kind != e.kind {
			problems = append(problems, fmt.Sprintf("%s: provider %q has kind %q, want %q", doc.page, e.slug, doc.kind, e.kind))
		}
		if !slices.Equal(doc.requiredPrograms, e.requiredPrograms) {
			problems = append(problems, fmt.Sprintf("%s: provider %q has required programs %v, want %v", doc.page, e.slug, doc.requiredPrograms, e.requiredPrograms))
		}
		if !slices.Equal(doc.conditionalPrograms, e.conditionalPrograms) {
			problems = append(problems, fmt.Sprintf("%s: provider %q has conditional programs %v, want %v", doc.page, e.slug, doc.conditionalPrograms, e.conditionalPrograms))
		}
		if !slices.Equal(doc.keys, e.keys) {
			problems = append(problems, fmt.Sprintf("%s: provider %q has keys %v, want %v", doc.page, e.slug, doc.keys, e.keys))
		}
	}
	for _, slug := range sortedKeys(documented) {
		if _, ok := actualMap[slug]; !ok {
			problems = append(problems, fmt.Sprintf("%s: lists provider %q with no manifest in providers/", documented[slug].page, slug))
		}
	}
	return problems, nil
}

// discoverBundledSkills matches providers/skill/bundled.go's embed pattern.
func discoverBundledSkills(root string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(root, "providers", "skill", "nicely*", "SKILL.md"))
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

// checkBundledSkillParity compares providers/skill/nicely*/SKILL.md with docs/reference/commands.md.
func checkBundledSkillParity(root string) ([]string, error) {
	actual, err := discoverBundledSkills(root)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(commandsDoc)))
	if os.IsNotExist(err) {
		if len(actual) > 0 || fileExists(root, userDocsMap) {
			return []string{commandsDoc + ": missing bundled skills reference"}, nil
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	documented := parseSkillTable(string(data))
	if documented == nil {
		return []string{commandsDoc + ": missing Bundled skills table with a Skill column"}, nil
	}
	var problems []string
	actualSet := map[string]bool{}
	for _, name := range actual {
		actualSet[name] = true
		if !documented[name] {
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
