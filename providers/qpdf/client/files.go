package client

import (
	"errors"
	"os"
	"path/filepath"
)

// ValidateInputFile requires a regular file and follows symlinks.
func ValidateInputFile(path, field string) error {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	case err != nil || !info.Mode().IsRegular():
		return &UsageError{Name: field, HintKey: "regular", Reason: "qpdf input must be a regular file"}
	default:
		return nil
	}
}

// ValidateOutputFile rejects stdout and existing non-regular destinations.
func ValidateOutputFile(path, field string) error {
	if path == "-" {
		return &UsageError{Name: field, HintKey: "output_file", Reason: "qpdf output must be a local file"}
	}
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return &UsageError{Name: field, HintKey: "output_file", Reason: "qpdf output must be a regular file"}
	}
	return nil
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
	return aErr == nil && bErr == nil && os.SameFile(a, b)
}
