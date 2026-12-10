package client

import (
	"errors"
	"os"
	"path/filepath"
)

func inputFileError(path, field string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	}
	return &UsageError{Name: field, HintKey: "regular", Reason: "qpdf input must be a regular file"}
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
		return &UsageError{Name: field, HintKey: key, Reason: "qpdf input and output paths must be distinct"}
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

// ValidateOutputPattern rejects generated filenames that would overwrite the input or its aliases.
func ValidateOutputPattern(input, pattern, field string, matches func(string, string) bool) error {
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
		if matches(base, inputBase) && sameDirectory(dir, inputDir) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "a generated output would overwrite the input"}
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
		if !matches(base, entry.Name()) {
			continue
		}
		info, statErr := os.Stat(filepath.Join(lookupDir, entry.Name()))
		if statErr == nil && os.SameFile(inputInfo, info) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "a generated output would overwrite the input"}
		}
	}
	return nil
}
