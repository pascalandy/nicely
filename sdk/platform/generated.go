package platform

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// MatchesGenerated tests the listed spelling and the name a numbered output
// would use. Only the filesystem can tell whether both denote the same entry.
func MatchesGenerated(dir, listed, prefix, suffix string, valid func(string) bool) bool {
	if valid(listed) {
		return true
	}
	end := len(listed) - len(suffix)
	if end <= len(prefix) {
		return false
	}
	candidate := prefix + listed[len(prefix):end] + suffix
	if !valid(candidate) {
		return false
	}
	if dir == "" {
		dir = "."
	}
	dir = strings.TrimSuffix(dir, "/") + "/"
	a, err := os.Lstat(dir + listed)
	if err != nil {
		return false
	}
	b, err := os.Lstat(dir + candidate)
	return err == nil && os.SameFile(a, b)
}

// PreserveGeneratedMode applies the permissions of an existing output to a
// private result. For a link, preserve the target's privacy without writing it.
func PreserveGeneratedMode(stage, path string, old fs.FileInfo) error {
	if old == nil {
		return nil
	}
	if old.Mode()&os.ModeSymlink != 0 {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		old = info
	}
	if !old.Mode().IsRegular() {
		return nil
	}
	if info, err := os.Lstat(stage); err != nil || !info.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	return os.Chmod(stage, old.Mode().Perm())
}

// ExistingFrames predicts confirmation from existing entries. The limit
// bounds possible frame numbers, not the work or the number of results.
// The staged files decide whether the input actually collides.
func ExistingFrames(dir, input, prefix, suffix string, width int, limit *int) ([]string, error) {
	lookup := dir
	if lookup == "" {
		lookup = "."
	} else {
		dir = strings.TrimRight(dir, "/") + "/"
	}
	entries, err := os.ReadDir(lookup)
	if err != nil {
		return nil, err
	}
	var source fs.FileInfo
	if input != "" {
		source, _ = os.Stat(input)
	}
	var found []string
	for _, entry := range entries {
		name := entry.Name()
		end := len(name) - len(suffix)
		if entry.IsDir() || end <= len(prefix) {
			continue
		}
		n, err := strconv.Atoi(name[len(prefix):end])
		if err != nil || n < 1 || limit != nil && n > *limit {
			continue
		}
		digits := strconv.Itoa(n)
		if max(width, len(digits)) != end-len(prefix) {
			continue
		}
		candidate := prefix + strings.Repeat("0", max(0, width-len(digits))) + digits + suffix
		selected, err := os.Lstat(dir + candidate)
		if err != nil {
			continue
		}
		if name != candidate {
			listed, err := entry.Info()
			if err != nil || !os.SameFile(listed, selected) {
				continue
			}
		}
		if source != nil {
			target, err := os.Stat(dir + candidate)
			if err == nil && os.SameFile(source, target) {
				continue
			}
		}
		found = append(found, dir+candidate)
	}
	return found, nil
}
