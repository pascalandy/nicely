package client

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ExistingClipSequence returns sorted existing <stem>-<digits><ext> paths in target.Dir.
func ExistingClipSequence(target ResolvedTarget) ([]string, error) {
	entries, err := os.ReadDir(target.Dir)
	if err != nil {
		return nil, &UsageError{Name: "output", HintKey: "output_directory", Reason: err.Error()}
	}
	var names []string
	for _, entry := range entries {
		if name := clipSpelling(target, entry.Name()); name != "" {
			names = append(names, name)
		}
	}
	sortClipSequenceNames(target.Base, names)
	names = slices.Compact(names)
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, joinDirBase(target.Dir, name))
	}
	return paths, nil
}

// A file system that ignores case can list CLIP-1.mp4 for the clip that clip-1.mp4 selects.
// Return the spelling of the requested output, or "" when the entry is not one of its clips.
func clipSpelling(target ResolvedTarget, entry string) string {
	if MatchesClipSequence(target.Base, entry) {
		return entry
	}
	ext := filepath.Ext(target.Base)
	stem := strings.TrimSuffix(entry, filepath.Ext(entry))
	name := strings.TrimSuffix(target.Base, ext) + "-" + stem[strings.LastIndex(stem, "-")+1:] + ext
	if !MatchesClipSequence(target.Base, name) {
		return ""
	}
	listed, err := os.Lstat(joinDirBase(target.Dir, entry))
	if err != nil {
		return ""
	}
	selected, err := os.Lstat(joinDirBase(target.Dir, name))
	if err != nil || !os.SameFile(listed, selected) {
		return ""
	}
	return name
}

func clipSequenceIndex(baseName, entryName string) (int, bool) {
	ext := filepath.Ext(baseName)
	stem := baseName[:len(baseName)-len(ext)]
	rest, ok := strings.CutPrefix(entryName, stem+"-")
	if !ok {
		return 0, false
	}
	digits, ok := strings.CutSuffix(rest, ext)
	if !ok || digits == "" || digits[0] < '0' || digits[0] > '9' {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, false
	}
	return n, true
}

func sortClipSequenceNames(baseName string, names []string) {
	slices.SortFunc(names, func(a, b string) int {
		ai, aOK := clipSequenceIndex(baseName, a)
		bi, bOK := clipSequenceIndex(baseName, b)
		if aOK && bOK && ai != bi {
			if ai < bi {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
}

// ClipSequenceConflicts reports existing numbered clips or sidecars in target.Dir.
func ClipSequenceConflicts(target ResolvedTarget, sidecarExts []string) (bool, error) {
	existing, err := ExistingClipSequence(target)
	if err != nil {
		return false, err
	}
	if len(existing) > 0 {
		return true, nil
	}
	for _, scPath := range SidecarTargetPaths(target, sidecarExts) {
		if _, statErr := os.Lstat(scPath); statErr == nil {
			return true, nil
		}
	}
	return false, nil
}
