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

// ExistingFrames formats the bounded sequence from frame one. Asking the
// filesystem about the exact name respects both padding and folder spelling.
func ExistingFrames(dir, prefix, suffix string, width, count int) ([]string, error) {
	if dir != "" {
		dir = strings.TrimRight(dir, "/") + "/"
	}
	var found []string
	for i := range count {
		digits := strconv.Itoa(i + 1)
		name := dir + prefix + strings.Repeat("0", max(0, width-len(digits))) + digits + suffix
		if _, err := os.Lstat(name); err == nil {
			found = append(found, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return found, nil
}
