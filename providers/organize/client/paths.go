package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// pathEntries records path types at one point in an operation.
// A true value denotes a directory. A false value denotes a regular file.
type pathEntries map[string]bool

func (entries pathEntries) occupied(path string) bool {
	_, ok := entries[path]
	return ok
}

func (entries pathEntries) addFile(path string) {
	entries[path] = false
	for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
		entries[dir] = true
	}
}

// All rules share the initial working tree snapshot. Replay only validated
// actions into it. Copies use a separate private tree until publication.
type workingPaths struct {
	entries  pathEntries
	numbered []match
	scanned  map[string]bool
	partial  map[string]bool
}

func (p *workingPaths) snapshot(root *os.Root, path string) {
	if info, err := root.Lstat(path); err == nil {
		p.entries[path] = info.IsDir()
	}
}

// A directory rule can move an existing sibling before the new numbered
// file is mentioned. Remember possible numbered occupants before execution.
func (p *workingPaths) snapshotSiblings(root *os.Root, dir string) {
	if p.scanned[dir] {
		return
	}
	if p.scanned == nil {
		p.scanned = make(map[string]bool)
	}
	p.scanned[dir] = true
	f, err := root.Open(dir)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	for {
		batch, err := f.ReadDir(128)
		for _, entry := range batch {
			if strings.Contains(entry.Name(), " ") && entry.Type().IsRegular() {
				p.entries[filepath.Join(dir, entry.Name())] = false
			}
		}
		if err != nil {
			return
		}
	}
}

// A failed move can leave both files. Its target is only a candidate
// for an exact later source event. It does not reserve a destination.
func (p *workingPaths) failedMove(target string) {
	if p == nil || target == "" {
		return
	}
	if p.partial == nil {
		p.partial = make(map[string]bool)
	}
	p.partial[target] = true
}

func (p *workingPaths) file(path string) bool {
	if dir, ok := p.entries[path]; ok {
		return !dir
	}
	return slices.ContainsFunc(p.numbered, func(m match) bool { return m.follows(path) })
}

func (r rule) workingEntries() pathEntries {
	if r.paths == nil {
		return nil
	}
	return r.paths.entries
}

func relativeName(base, path string) string {
	if !filepath.IsAbs(path) {
		return path
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) {
		return ""
	}
	return rel
}

func (p *workingPaths) relocate(base, src, dst string, numbered bool) {
	if p == nil {
		return
	}
	from, to := relativeName(base, src), relativeName(base, dst)
	if from == "" || to == "" {
		return
	}
	// A later source event can confirm a file left by a partial move.
	// Like an initial occupant, it does not consume a pending rename.
	if !p.entries.occupied(from) && !p.partial[from] {
		if i := slices.IndexFunc(p.numbered, func(m match) bool { return m.follows(from) }); i >= 0 {
			p.numbered = slices.Delete(p.numbered, i, i+1)
		}
	}
	delete(p.entries, from)
	delete(p.partial, from)
	if numbered {
		// The tool reports the requested name until a later action identifies
		// the numbered file. Never replace the existing occupant in the model.
		p.numbered = append(p.numbered, match{next: to, numbered: true})
	} else {
		p.entries.addFile(to)
	}
}

// A move or copy can create parent directories before the file operation fails.
// Count only directories observed under the verified destination, in order.
func (entries pathEntries) observeParents(base, path string) {
	if entries == nil || !filepath.IsLocal(path) {
		return
	}
	dir := filepath.Dir(path)
	if dir == "." {
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return
	}
	defer func() { _ = root.Close() }()
	prefix := ""
	for _, part := range strings.Split(dir, string(filepath.Separator)) {
		prefix = filepath.Join(prefix, part)
		info, err := root.Lstat(prefix)
		if err != nil || !info.IsDir() {
			return
		}
		entries[prefix] = true
	}
}
