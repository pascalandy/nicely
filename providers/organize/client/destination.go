package client

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func sourceInRule(path string, r rule) bool {
	if !filepath.IsLocal(path) {
		return false
	}
	// Organize tests the final suffix of the original file. Leading dots
	// alone do not introduce an extension. All filters must match.
	ext := strings.TrimPrefix(filepath.Ext(strings.TrimLeft(filepath.Base(path), ".")), ".")
	for _, filter := range r.Filters {
		if ext == "" {
			return false
		}
		names := strings.Fields(filter["extension"])
		matched := len(names) == 0
		for _, name := range names {
			if strings.EqualFold(ext, strings.TrimPrefix(name, ".")) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, loc := range r.Locations {
		if filepath.Clean(loc) == filepath.Dir(path) {
			return true
		}
	}
	return len(r.Locations) == 0
}

// Check the tool's raw destination before any display or publication rewrite.
// Organize treats an extensionless target or an existing directory as a folder.
func destination(e event, prescribed, base, stage string, conflict bool, copies []stagedCopy) (string, bool) {
	if e.Sender == "rename" {
		return filepath.Join(filepath.Dir(e.Path), prescribed), e.Msg == "Renaming to "+prescribed
	}
	prefix := "Move to "
	staged := e.Sender == "copy" && stage != ""
	if e.Sender == "copy" {
		prefix = "Copy to "
	}
	if staged {
		base = stage
	}
	path, ok := strings.CutPrefix(e.Msg, prefix)
	if !ok || !filepath.IsAbs(base) || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", false
	}
	rel, err := filepath.Rel(base, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", false
	}
	expected := requestedPath(prescribed, e.Path, base, staged, copies)
	if staged {
		used := make(map[string]bool, len(copies))
		for _, c := range copies {
			// Earlier copies reserve their parent directories too.
			for path := c.rel; path != "."; path = filepath.Dir(path) {
				used[path] = true
			}
		}
		if used[expected] != conflict {
			return "", false
		}
		// Within the private stage every earlier allocation is known.
		// A collision cannot justify an arbitrary numbered destination.
		ext := filepath.Ext(expected)
		if ext == filepath.Base(expected) {
			ext = ""
		}
		stem := strings.TrimSuffix(expected, ext)
		for n := 2; used[expected]; n++ {
			expected = stem + " " + strconv.Itoa(n) + ext
		}
		return rel, rel == expected
	}
	if !(match{next: expected, numbered: conflict}).follows(rel) {
		return "", false
	}
	return path, true
}

// Conflict notices identify the original target, before numbering.
func matchesConflict(e event, step map[string]string, base, stage string, copies []stagedCopy) bool {
	for action, name := range step {
		var target string
		if action == "rename" {
			target = filepath.Join(filepath.Dir(e.Path), name)
		} else {
			staged := action == "copy" && stage != ""
			if staged {
				base = stage
			}
			target = filepath.Join(base, requestedPath(name, e.Path, base, staged, copies))
		}
		return e.Msg == `"`+target+`" already exists! (Conflict mode is "rename_new")`
	}
	return false
}

func requestedPath(name, src, base string, staged bool, copies []stagedCopy) string {
	expected := filepath.Clean(name)
	folder := !strings.Contains(filepath.Base(expected), ".")
	if staged {
		// Staging starts empty. Only earlier copies can establish a folder.
		for _, c := range copies {
			if strings.HasPrefix(c.rel, expected+string(filepath.Separator)) {
				folder = true
				break
			}
		}
	} else if info, err := os.Stat(filepath.Join(base, expected)); err == nil && info.IsDir() {
		folder = true
	}
	if folder {
		return filepath.Join(expected, filepath.Base(src))
	}
	return expected
}

// The conflict was already checked against the declared destination.
// Only simulation copies directly to the requested destination. Real copies
// use a private staging directory and must have a verified output.
func sameResource(path string, step map[string]string, base string, sim bool) bool {
	if name, ok := step["rename"]; ok {
		return name == filepath.Base(path)
	}
	dst, ok := step["move"]
	if !ok && sim {
		dst, ok = step["copy"]
	}
	if !ok {
		return false
	}
	target := filepath.Join(base, requestedPath(dst, path, base, false, nil))
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	return target == path
}
