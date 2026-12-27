package client

import (
	"fmt"
	"os"
	"path/filepath"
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

// ValidateClipSequenceGuards checks that no generated clip aliases the input or another output.
func ValidateClipSequenceGuards(input string, target ResolvedTarget, sidecarExts []string) error {
	if err := ValidateDistinctFromTarget(input, target, "output"); err != nil {
		return err
	}
	if _, err := os.Stat(input); err != nil {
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
	scTargets, err := validateSidecarsResolved([]string{input}, target, sidecarExts)
	if err != nil {
		return err
	}
	for _, scTarget := range scTargets {
		if sameDirectory(scTarget.Dir, target.Dir) && MatchesClipSequence(target.Base, scTarget.Base) {
			return outputCollisionError("sidecar path aliases numbered clip destination")
		}
	}
	return validateExistingClipTargets(input, target, scTargets)
}

func validateExistingClipTargets(input string, target ResolvedTarget, scTargets []ResolvedTarget) error {
	entries, err := os.ReadDir(target.Dir)
	if err != nil {
		return nil
	}
	var seen []ResolvedTarget
	for _, entry := range entries {
		if !MatchesClipSequence(target.Base, entry.Name()) {
			continue
		}
		entryPath := joinDirBase(target.Dir, entry.Name())
		clipTarget, resErr := ResolveOutputTarget(entryPath, "output")
		if resErr != nil {
			return resErr
		}
		if err := ValidateDistinctFromTarget(input, clipTarget, "output"); err != nil {
			return err
		}
		if targetsAlias(clipTarget, target) {
			return outputCollisionError("numbered clip path aliases output destination")
		}
		if sameDirectory(clipTarget.Dir, target.Dir) && clipTarget.Base != entry.Name() && MatchesClipSequence(target.Base, clipTarget.Base) {
			return outputCollisionError("numbered clip path aliases another clip destination")
		}
		for _, prev := range seen {
			if targetsAlias(clipTarget, prev) {
				return outputCollisionError("numbered clip paths alias the same destination")
			}
		}
		for _, scTarget := range scTargets {
			if targetsAlias(clipTarget, scTarget) {
				return outputCollisionError("numbered clip path aliases sidecar destination")
			}
		}
		seen = append(seen, clipTarget)
	}
	return nil
}

// ValidateSidecarGuards prevents retimed sidecars from overwriting inputs, input sidecars, or outputs.
func ValidateSidecarGuards(inputs []string, target ResolvedTarget, sidecarExts []string) error {
	_, err := validateSidecarsResolved(inputs, target, sidecarExts)
	return err
}

func validateSidecarsResolved(inputs []string, target ResolvedTarget, sidecarExts []string) ([]ResolvedTarget, error) {
	if len(sidecarExts) == 0 {
		return nil, nil
	}
	scTargets := make([]ResolvedTarget, 0, len(sidecarExts))
	for _, scPath := range SidecarTargetPaths(target, sidecarExts) {
		scTarget, err := ResolveOutputTarget(scPath, "output")
		if err != nil {
			return nil, err
		}
		if targetsAlias(scTarget, target) {
			return nil, outputCollisionError("sidecar path aliases output destination")
		}
		for _, prev := range scTargets {
			if targetsAlias(scTarget, prev) {
				return nil, outputCollisionError("sidecar paths alias the same destination")
			}
		}
		if err := validateSidecarAgainstInputs(inputs, scTarget, sidecarExts); err != nil {
			return nil, err
		}
		scTargets = append(scTargets, scTarget)
	}
	return scTargets, nil
}

func validateSidecarAgainstInputs(inputs []string, scTarget ResolvedTarget, sidecarExts []string) error {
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
	return nil
}

func targetsAlias(a, b ResolvedTarget) bool {
	if a.Resolved == b.Resolved || a.Raw == b.Raw || a.Resolved == b.Raw || a.Raw == b.Resolved {
		return true
	}
	if a.Base == b.Base && sameDirectory(a.Dir, b.Dir) {
		return true
	}
	return a.Info != nil && b.Info != nil && os.SameFile(a.Info, b.Info)
}

func outputCollisionError(reason string) *UsageError {
	return &UsageError{Name: "output", HintKey: "distinct_paths", Reason: reason}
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
