package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/pascalandy/nicely/sdk/i18n"
)

type owner struct {
	name   string
	relDir string
	dir    string
	domain string
}

// discoverOwners finds core, sdk, and every first-party provider locales
// folder under root. It excludes testdata and template.
func discoverOwners(root string) ([]owner, error) {
	var out []owner
	for _, base := range []struct {
		name, rel string
	}{
		{"core", "internal/cli/locales"},
		{"sdk", "sdk/i18n/locales"},
	} {
		dir := filepath.Join(root, filepath.FromSlash(base.rel))
		if !fileExists(filepath.Join(dir, "en.toml")) {
			return nil, fmt.Errorf("missing %s/en.toml", base.rel)
		}
		out = append(out, owner{name: base.name, relDir: base.rel, dir: dir})
	}
	entries, err := os.ReadDir(filepath.Join(root, "providers"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	var providers []owner
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		rel := "providers/" + name + "/locales"
		dir := filepath.Join(root, "providers", name, "locales")
		if !fileExists(filepath.Join(dir, "en.toml")) {
			continue
		}
		domain, err := readProviderSlug(filepath.Join(root, "providers", name, "manifest.toml"), name)
		if err != nil {
			return nil, err
		}
		providers = append(providers, owner{name: name, relDir: rel, dir: dir, domain: domain})
	}
	slices.SortFunc(providers, func(a, b owner) int { return strings.Compare(a.name, b.name) })
	return append(out, providers...), nil
}

func readProviderSlug(manifestPath, fallback string) (string, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", err
	}
	var mf struct {
		Domain string `toml:"domain"`
		Name   string `toml:"name"`
	}
	if err := toml.Unmarshal(data, &mf); err != nil {
		return "", fmt.Errorf("%s: %w", manifestPath, err)
	}
	if mf.Domain == "" {
		return fallback, nil
	}
	if mf.Name != "" {
		return mf.Domain + "-" + mf.Name, nil
	}
	return mf.Domain, nil
}

func selectOwners(all []owner, names []string) ([]owner, error) {
	if len(names) == 0 {
		return all, nil
	}
	byName := make(map[string]owner, len(all))
	for _, o := range all {
		byName[o.name] = o
	}
	var out []owner
	seen := map[string]bool{}
	for _, name := range names {
		o, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown owner %q (use core, sdk, or a provider name)", name)
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, o)
		}
	}
	return out, nil
}

// readOrderedCatalog parses a TOML catalog file and returns its entry IDs in
// declaration order along with the raw entry maps.
func readOrderedCatalog(path string) ([]string, map[string]map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var raw map[string]map[string]any
	md, err := toml.Decode(string(data), &raw)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if raw == nil {
		raw = map[string]map[string]any{}
	}
	var order []string
	seen := map[string]bool{}
	for _, key := range md.Keys() {
		if len(key) == 1 && !seen[key[0]] {
			if _, ok := raw[key[0]]; ok {
				seen[key[0]] = true
				order = append(order, key[0])
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(raw)) {
		if !seen[id] {
			order = append(order, id)
		}
	}
	return order, raw, nil
}

func entryForms(entry map[string]any) i18n.Forms {
	str := func(k string) string {
		s, _ := entry[k].(string)
		return s
	}
	return i18n.Forms{
		Zero:  str("zero"),
		One:   str("one"),
		Two:   str("two"),
		Few:   str("few"),
		Many:  str("many"),
		Other: str("other"),
	}
}

// tomlQuote formats s as a valid TOML v1.0 basic string, preserving readable
// UTF-8 runes across all scripts.
func tomlQuote(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if r < 0x20 || r == 0x7f {
				_, _ = fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
