package client

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// SubtitleSidecarExts lists extensions auto-editor auto-retimes beside outputs.
var SubtitleSidecarExts = []string{".srt", ".vtt", ".ass", ".ssa"}

// ActiveSidecarExts finds sibling subtitle extensions auto-editor will retime.
func ActiveSidecarExts(inputs []string) []string {
	found := map[string]bool{}
	for _, input := range inputs {
		paths := []string{input}
		if resolved, err := filepath.EvalSymlinks(input); err == nil && resolved != input {
			paths = append(paths, resolved)
		}
		for _, p := range paths {
			dir, base := filepath.Split(p)
			ext := filepath.Ext(base)
			stem := base[:len(base)-len(ext)]
			if stem == "" {
				continue
			}
			for _, subExt := range SubtitleSidecarExts {
				if info, err := os.Stat(dir + stem + subExt); err == nil && info.Mode().IsRegular() {
					found[subExt] = true
				}
			}
		}
	}
	var active []string
	for _, subExt := range SubtitleSidecarExts {
		if found[subExt] {
			active = append(active, subExt)
		}
	}
	return active
}

// SidecarTargetPaths returns the resolved sidecar paths for an output target.
func SidecarTargetPaths(target ResolvedTarget, exts []string) []string {
	if len(exts) == 0 {
		return nil
	}
	ext := filepath.Ext(target.Base)
	stem := target.Base[:len(target.Base)-len(ext)]
	paths := make([]string, 0, len(exts))
	for _, subExt := range exts {
		paths = append(paths, joinDirBase(target.Dir, stem+subExt))
	}
	return paths
}

// MatchesClipSequence reports whether entryName matches <stem>-<digits><ext>.
func MatchesClipSequence(baseName, entryName string) bool {
	ext := filepath.Ext(baseName)
	stem := baseName[:len(baseName)-len(ext)]
	rest, ok := strings.CutPrefix(entryName, stem+"-")
	if !ok {
		return false
	}
	digits, ok := strings.CutSuffix(rest, ext)
	if !ok || digits == "" {
		return false
	}
	_, err := strconv.Atoi(digits)
	return err == nil && digits[0] >= '0' && digits[0] <= '9'
}

// ValidateClipSequenceGuards checks that no generated clip aliases the input.
func ValidateClipSequenceGuards(input string, target ResolvedTarget, sidecarExts []string) error {
	if err := ValidateDistinctFromTarget(input, target, "output"); err != nil {
		return err
	}
	inInfo, err := os.Stat(input)
	if err != nil {
		return inputFileError(input, "input", err)
	}
	candidates := []string{input}
	if resolved, err := filepath.EvalSymlinks(input); err == nil && resolved != input {
		candidates = append(candidates, resolved)
	}
	for _, cand := range candidates {
		inDir, inBase := filepath.Split(cand)
		if MatchesClipSequence(target.Base, inBase) && sameDirectory(inDir, target.Dir) {
			return distinctPathError("output")
		}
	}
	entries, err := os.ReadDir(target.Dir)
	if err == nil {
		for _, entry := range entries {
			if !MatchesClipSequence(target.Base, entry.Name()) {
				continue
			}
			entryPath := joinDirBase(target.Dir, entry.Name())
			if _, resErr := ResolveOutputTarget(entryPath, "output"); resErr != nil {
				return resErr
			}
			if info, statErr := os.Stat(entryPath); statErr == nil && os.SameFile(inInfo, info) {
				return distinctPathError("output")
			}
		}
	}
	return ValidateSidecarGuards([]string{input}, target, sidecarExts)
}

// ValidateSidecarGuards prevents retimed sidecars from overwriting input files or input sidecars.
func ValidateSidecarGuards(inputs []string, target ResolvedTarget, sidecarExts []string) error {
	if len(sidecarExts) == 0 {
		return nil
	}
	for _, scPath := range SidecarTargetPaths(target, sidecarExts) {
		scTarget, err := ResolveOutputTarget(scPath, "output")
		if err != nil {
			return err
		}
		for _, input := range inputs {
			if err := ValidateDistinctFromTarget(input, scTarget, "output"); err != nil {
				return err
			}
			inPaths := []string{input}
			if resolved, evalErr := filepath.EvalSymlinks(input); evalErr == nil && resolved != input {
				inPaths = append(inPaths, resolved)
			}
			for _, p := range inPaths {
				dir, base := filepath.Split(p)
				ext := filepath.Ext(base)
				stem := base[:len(base)-len(ext)]
				for _, subExt := range sidecarExts {
					inSidecar := dir + stem + subExt
					if _, statErr := os.Stat(inSidecar); statErr == nil {
						if err := ValidateDistinctFromTarget(inSidecar, scTarget, "output"); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

// ContiguousClipSequence returns the 0-based contiguous run <stem>-0<ext>, <stem>-1<ext>, ...
func ContiguousClipSequence(target ResolvedTarget) ([]string, error) {
	entries, err := os.ReadDir(target.Dir)
	if err != nil {
		return nil, &UsageError{Name: "output", HintKey: "output_directory", Reason: err.Error()}
	}
	present := make(map[string]bool, len(entries))
	for _, entry := range entries {
		present[entry.Name()] = true
	}
	ext := filepath.Ext(target.Base)
	stem := target.Base[:len(target.Base)-len(ext)]
	var paths []string
	for i := range len(entries) {
		name := fmt.Sprintf("%s-%d%s", stem, i, ext)
		if !present[name] {
			break
		}
		paths = append(paths, joinDirBase(target.Dir, name))
	}
	return paths, nil
}

// ExistingClipSequence returns sorted existing <stem>-<digits><ext> paths in target.Dir.
func ExistingClipSequence(target ResolvedTarget) ([]string, error) {
	entries, err := os.ReadDir(target.Dir)
	if err != nil {
		return nil, &UsageError{Name: "output", HintKey: "output_directory", Reason: err.Error()}
	}
	var names []string
	for _, entry := range entries {
		if MatchesClipSequence(target.Base, entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sortClipSequenceNames(target.Base, names)
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, joinDirBase(target.Dir, name))
	}
	return paths, nil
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
