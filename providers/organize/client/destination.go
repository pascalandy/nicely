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
			used[c.rel] = true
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
