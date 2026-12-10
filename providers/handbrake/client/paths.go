package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ValidateOutputFile checks that path names a writable file inside an existing directory.
func ValidateOutputFile(path, field string) error {
	_, _, err := resolveOutputTarget(path, field)
	return err
}

// ValidateDistinctPaths forbids identical resolved source and destination paths.
func ValidateDistinctPaths(input, output, field string) error {
	if input == "" || output == "" {
		return nil
	}
	inPaths := aliasCandidates(input)
	outPaths := aliasCandidates(output)
	for _, aPath := range inPaths {
		aInfo, aErr := os.Stat(aPath)
		aDir, aName := filepath.Split(aPath)
		for _, bPath := range outPaths {
			bInfo, bErr := os.Stat(bPath)
			match := aPath == bPath || aErr == nil && bErr == nil && os.SameFile(aInfo, bInfo)
			bDir, bName := filepath.Split(bPath)
			if match || aName != "" && aName == bName && sameDirectory(aDir, bDir) {
				return &UsageError{Name: field, HintKey: "same_path", Reason: "input and output resolve to the same file"}
			}
		}
	}
	return nil
}

func aliasCandidates(path string) []string {
	out := []string{path}
	add := func(p string) {
		if p == "" {
			return
		}
		for _, existing := range out {
			if existing == p {
				return
			}
		}
		out = append(out, p)
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		add(resolved)
		add(evalExistingPath(resolved))
	}
	if resolved, err := resolveDestination(path); err == nil {
		add(resolved)
		add(evalExistingPath(resolved))
	}
	return out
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

func resolveOutputTarget(path, field string) (string, os.FileInfo, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "output must be a regular local file"}
	if path == "" || path == "-" {
		return "", nil, invalidFile
	}
	if strings.IndexByte(path, 0) >= 0 {
		return "", nil, &UsageError{Name: field, HintKey: "nul", Reason: field + " contains a NUL byte"}
	}
	invalidDir := &UsageError{Name: field, HintKey: "output_directory", Reason: "output needs an existing parent directory"}
	resolved, err := resolveDestination(path)
	if err != nil {
		return "", nil, invalidDir
	}
	dir, base := filepath.Split(resolved)
	if base == "" || base == "." || base == ".." {
		return "", nil, invalidFile
	}
	if dir == "" {
		dir = "."
	}
	parent, err := os.Stat(dir)
	if err != nil || !parent.IsDir() {
		return "", nil, invalidDir
	}
	info, err := os.Stat(resolved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, invalidDir
	}
	if info != nil && !info.Mode().IsRegular() {
		return "", nil, invalidFile
	}
	return resolved, info, nil
}

// resolveDestination follows symlinks before lexical normalization so directory-symlink .. segments match OS semantics.
func resolveDestination(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return resolveMissingParent(path), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return evalExistingPath(path), nil
		}
		resolved, err := filepath.EvalSymlinks(path)
		if !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return "", err
			}
			return evalExistingPath(resolved), nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		path = target
	}
	return "", errors.New("too many output symlinks")
}

func evalExistingPath(path string) string {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return path
	}
	if abs, absErr := filepath.Abs(resolved); absErr == nil {
		if evalAbs, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
			return evalAbs
		}
		return abs
	}
	return resolved
}

func resolveMissingParent(path string) string {
	dir, base := filepath.Split(path)
	if base == "" || base == "." || base == ".." {
		return path
	}
	lookup := dir
	if lookup == "" {
		lookup = "."
	}
	realDir, err := filepath.EvalSymlinks(lookup)
	if err != nil {
		return path
	}
	if absDir, absErr := filepath.Abs(realDir); absErr == nil {
		if evalAbs, evalErr := filepath.EvalSymlinks(absDir); evalErr == nil {
			realDir = evalAbs
		} else {
			realDir = absDir
		}
	}
	return filepath.Join(realDir, base)
}
