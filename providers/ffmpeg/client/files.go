package client

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func inputFileError(path, field string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	}
	return &UsageError{Name: field, HintKey: "regular", Reason: "ffmpeg input must be a regular file"}
}

// ValidateInputFile requires a regular file and follows symlinks.
func ValidateInputFile(path, field string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return inputFileError(path, field, err)
	}
	return nil
}

// ValidateOutputFile requires a regular destination or a new file in an existing directory.
func ValidateOutputFile(path, field string) error {
	_, _, err := resolveOutputTarget(path, field)
	return err
}

func validateWritePaths(input, output string) error {
	if err := ValidateOutputFile(output, "output"); err != nil {
		return err
	}
	return ValidateDistinctPaths(input, output, "output")
}

// ValidateDistinctPaths rejects paths that name the same file, including aliases.
func ValidateDistinctPaths(first, second, field string) error {
	if first == "" || second == "" {
		return nil
	}
	a, aErr := os.Stat(first)
	b, bErr := os.Stat(second)
	match := first == second || aErr == nil && bErr == nil && os.SameFile(a, b)
	aDir, aName := filepath.Split(first)
	bDir, bName := filepath.Split(second)
	if match || aName == bName && sameDirectory(aDir, bDir) {
		key := "distinct_paths"
		if field == "output" {
			key = "distinct_input_output"
		}
		return &UsageError{Name: field, HintKey: key, Reason: "ffmpeg input and output paths must be distinct"}
	}
	return nil
}

func sameDirectory(first, second string) bool {
	if first == "" {
		first = "."
	}
	if second == "" {
		second = "."
	}
	a, aErr := os.Stat(first)
	b, bErr := os.Stat(second)
	return aErr == nil && bErr == nil && a.IsDir() && os.SameFile(a, b)
}

// MatchesFramePattern reports whether name can be produced by an image2 pattern.
func MatchesFramePattern(pattern, name string) bool {
	if pattern == "" {
		return false
	}
	prefix, suffix, ok := splitPrintfInt(pattern)
	if !ok {
		return pattern == name
	}
	rest, found := strings.CutPrefix(name, prefix)
	if !found {
		return false
	}
	digits, found := strings.CutSuffix(rest, suffix)
	if !found || digits == "" {
		return false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	_, err := strconv.Atoi(digits)
	return err == nil
}

func splitPrintfInt(pattern string) (string, string, bool) {
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '%' {
			continue
		}
		if i+1 < len(pattern) && pattern[i+1] == '%' {
			i++
			continue
		}
		j := i + 1
		if j < len(pattern) && pattern[j] == '0' {
			j++
		}
		for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
			j++
		}
		if j < len(pattern) && pattern[j] == 'd' {
			return pattern[:i], pattern[j+1:], true
		}
	}
	return "", "", false
}

// ValidateOutputPattern rejects generated frame filenames that overwrite an input.
func ValidateOutputPattern(input, pattern, field string) error {
	inputInfo, err := os.Stat(input)
	if err != nil {
		return inputFileError(input, "input", err)
	}
	resolved, err := filepath.EvalSymlinks(input)
	if err != nil {
		return inputFileError(input, "input", err)
	}
	dir, base := filepath.Split(pattern)
	for _, path := range []string{input, resolved} {
		inputDir, inputBase := filepath.Split(path)
		if MatchesFramePattern(base, inputBase) && sameDirectory(dir, inputDir) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "generated frames would overwrite the input"}
		}
	}
	lookupDir := dir
	if lookupDir == "" {
		lookupDir = "."
	}
	entries, err := os.ReadDir(lookupDir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		if !MatchesFramePattern(base, entry.Name()) {
			continue
		}
		info, statErr := os.Stat(dir + entry.Name())
		if statErr == nil && os.SameFile(inputInfo, info) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "generated frames would overwrite the input"}
		}
	}
	return nil
}

// IsPattern reports whether path contains an image2 printf placeholder.
func IsPattern(path string) bool {
	_, base := filepath.Split(path)
	_, _, ok := splitPrintfInt(base)
	return ok
}

// PatternMatches lists files in pattern's directory matching its frame format.
func PatternMatches(pattern string) ([]string, error) {
	dir, base := filepath.Split(pattern)
	lookup := dir
	if lookup == "" {
		lookup = "."
	}
	entries, err := os.ReadDir(lookup)
	if err != nil {
		return nil, err
	}
	var matched []string
	for _, entry := range entries {
		if MatchesFramePattern(base, entry.Name()) {
			matched = append(matched, dir+entry.Name())
		}
	}
	return matched, nil
}
