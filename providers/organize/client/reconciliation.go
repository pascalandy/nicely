package client

import (
	"path/filepath"
	"slices"
	"strings"
)

// Organize numbers rules before tag selection. Leave inactive slots empty so
// an event cannot claim the actions of a rule that should never have run.
func activeRules(rules []rule, filter string) []rule {
	var tags []string
	if filter != "" {
		tags = strings.Split(filter, ",")
	}
	active := make([]rule, len(rules))
	for i, r := range rules {
		switch {
		case slices.Contains(r.Tags, "always"):
		case slices.Contains(r.Tags, "never") && !slices.Contains(tags, "never"):
			continue
		case len(tags) > 0 && !slices.ContainsFunc(r.Tags, func(tag string) bool { return slices.Contains(tags, tag) }):
			continue
		}
		active[i] = r
	}
	return active
}

// An interrupted chain can span multiple messages bearing a different
// rule number. Follow its paths only to exclude them from later results.
type brokenPaths struct {
	base      string
	paths     map[string]bool
	numbered  []match
	conflicts map[string]bool
}

func (b *brokenPaths) absolute(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(b.base, path)
}

func (b *brokenPaths) remember(m match) {
	b.paths[b.absolute(m.path)] = true
	for _, path := range m.history {
		b.paths[b.absolute(path)] = true
	}
	if m.next != "" {
		if m.numbered {
			b.numbered = append(b.numbered, match{next: b.absolute(m.next), numbered: true})
		} else {
			b.paths[b.absolute(m.next)] = true
		}
	}
}

func (b *brokenPaths) fragment(e event) bool {
	path := b.absolute(e.Path)
	if !b.paths[path] {
		i := slices.IndexFunc(b.numbered, func(m match) bool { return m.follows(path) })
		if i < 0 {
			return false
		}
		// The first observed continuation resolves this collision. Sibling
		// numbers may be independent inputs to a later rule.
		b.numbered = slices.Delete(b.numbered, i, i+1)
	}
	b.paths[path] = true
	if e.Sender == "conflict" && e.Level != "error" {
		if b.conflicts == nil {
			b.conflicts = make(map[string]bool)
		}
		b.conflicts[path] = true
		return true
	}
	collided := b.conflicts[path]
	delete(b.conflicts, path)
	if e.Level != "error" {
		if name, ok := strings.CutPrefix(e.Msg, "Renaming to "); ok && filepath.IsLocal(name) && filepath.Base(name) == name {
			target := filepath.Join(filepath.Dir(path), name)
			if collided {
				b.numbered = append(b.numbered, match{next: target, numbered: true})
			} else {
				b.paths[target] = true
			}
		}
		if dst, ok := strings.CutPrefix(e.Msg, "Move to "); ok && filepath.IsAbs(dst) {
			b.paths[dst] = true
		}
	}
	return true
}
