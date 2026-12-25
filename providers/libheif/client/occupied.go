package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// neighbors gives the files that a forced call can replace, as they are before the decoding.
// The numbered names are unknown then, so it takes each name that can become one of them.
func (r Request) neighbors() (map[string]fs.FileInfo, error) {
	if !r.Force {
		return nil, nil
	}
	dir, name := filepath.Split(r.Output)
	if dir == "" {
		dir = "."
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	ext := filepath.Ext(name)
	found := map[string]fs.FileInfo{}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), strings.TrimSuffix(name, ext)) || !strings.HasSuffix(e.Name(), ext) {
			continue
		}
		// A file that vanished meanwhile is no neighbor.
		if info, err := e.Info(); err == nil {
			found[e.Name()] = info
		}
	}
	return found, nil
}

// unchanged reports whether a path still holds the same file with the same mode, or still nothing.
func unchanged(path string, was fs.FileInfo) bool {
	now, err := os.Lstat(path)
	if was == nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	return err == nil && os.SameFile(was, now) && was.Mode() == now.Mode()
}

// allow stops at an occupied path that the caller did not allow to replace.
// With --force, it stops at a path that changed during the decoding.
func (r Request) allow(f *File, before map[string]fs.FileInfo) error {
	if err := platform.CheckDistinctPaths(r.Input, f.Path); err != nil {
		return invalid("output", "%s", err)
	}
	if r.Force && !unchanged(f.Path, before[filepath.Base(f.Path)]) {
		return &ConflictError{f.Path}
	}
	err := platform.FileOutput{Path: f.Path}.Check()
	switch {
	case err == nil:
		return nil
	case !errors.Is(err, fs.ErrExist):
		return invalid("output", "%s", err)
	case !r.Force && (r.DryRun || r.Confirm == nil):
		return &OverwriteRequiredError{f.Path}
	}
	if f.was, err = os.Lstat(f.Path); err != nil {
		return &ConflictError{f.Path}
	}
	if !r.Force {
		if err := r.Confirm(f.Path); err != nil {
			return err
		}
	}
	f.replaces = true
	return nil
}
