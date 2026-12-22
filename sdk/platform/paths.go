package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// ErrSamePath reports that an input and output path resolve to the same entry.
var ErrSamePath = errors.New("paths refer to the same file")

// CheckRegularInput verifies that path names an existing, readable regular file
// without blocking on named pipes and without altering symlinks or ".." segments.
func CheckRegularInput(path string) error {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return &fs.PathError{Op: "input", Path: path, Err: fs.ErrInvalid}
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	info, statErr := f.Stat()
	_ = f.Close()
	if statErr != nil {
		return statErr
	}
	if !info.Mode().IsRegular() {
		return &fs.PathError{Op: "input", Path: path, Err: fs.ErrInvalid}
	}
	return nil
}

// CheckDistinctPaths rejects two paths that name the same file, link alias,
// or same filename in the same resolved parent directory.
func CheckDistinctPaths(first, second string) error {
	if first == "" || second == "" {
		return nil
	}
	if first == second {
		return ErrSamePath
	}
	a, aErr := os.Stat(first)
	b, bErr := os.Stat(second)
	if aErr == nil && bErr == nil && os.SameFile(a, b) {
		return ErrSamePath
	}
	firstDir, firstBase := filepath.Split(first)
	secondDir, secondBase := filepath.Split(second)
	if firstBase != "" && firstBase == secondBase && sameDirectory(firstDir, secondDir) {
		return ErrSamePath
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

// FileArg protects a relative path that starts with "-" from flag parsing
// without changing absolute paths or symlink semantics.
func FileArg(path string) string {
	if len(path) > 0 && path[0] == '-' {
		return "./" + path
	}
	return path
}
