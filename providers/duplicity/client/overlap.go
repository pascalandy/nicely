package client

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type (
	directoryID struct {
		device int64
		inode  uint64
	}
	directorySet map[directoryID]bool
)

func identity(info fs.FileInfo) (directoryID, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return directoryID{}, false
	}
	return directoryID{int64(st.Dev), st.Ino}, true
}

// Repeated directory identities can form a mount cycle. Stop before descending.
func (seen directorySet) enter(info fs.FileInfo) bool {
	id, ok := identity(info)
	if !ok || seen[id] {
		return false
	}
	seen[id] = true
	return true
}

// A bind mount of a source subdirectory can hide the source from the
// destination's ancestor chain. Compare the parent before creating any work.
func checkSourceParent(source, parent string) error {
	if canSkipSourceWalk(source, parent) {
		return nil
	}
	info, err := os.Stat(parent)
	if err != nil {
		return ErrInvalid
	}
	return checkSourceTree(source, info)
}

func checkSourceTree(source string, parent fs.FileInfo) error {
	seen := directorySet{}
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return ErrInvalid
		}
		if !entry.IsDir() {
			if path == source {
				return ErrInvalid
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.IsDir() || os.SameFile(info, parent) || !seen.enter(info) {
			return ErrInvalid
		}
		return nil
	})
}

// A parent can resolve outside the destination through a link inside it.
// Follow each component before cleaning ".." so the requested name stays usable.
func (removed directorySet) independentParent(parent string) bool {
	if !filepath.IsAbs(parent) {
		wd, err := os.Getwd()
		if err != nil {
			return false
		}
		parent = wd + "/" + parent
	}
	dir := "/"
	links := 0
	for parent != "" {
		part, rest, _ := strings.Cut(parent, "/")
		parent = rest
		if part == "" || part == "." {
			continue
		}
		next := filepath.Join(dir, part)
		info, err := os.Lstat(next)
		if err != nil {
			return false
		}
		if info.Mode()&os.ModeSymlink != 0 {
			links++
			if links > 40 {
				return false
			}
			target, err := os.Readlink(next)
			if err != nil {
				return false
			}
			if filepath.IsAbs(target) {
				dir = "/"
			}
			parent = target + "/" + rest
			continue
		}
		id, ok := identity(info)
		if !info.IsDir() || !ok || removed[id] {
			return false
		}
		dir = next
	}
	return true
}
