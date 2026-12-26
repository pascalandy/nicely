package client

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Unreadable names what rmlint leaves out without a word: it exits 0 when it cannot read a file or a folder of the scan.
type Unreadable struct {
	Count int
	First string
}

// findUnreadable walks the roots as rmlint does: no symlink, and no hidden entry below a root.
func (r Request) findUnreadable(ctx context.Context, roots ...string) (Unreadable, error) {
	var found Unreadable
	seen := map[string]bool{}
	for _, root := range roots {
		real, err := filepath.EvalSymlinks(root)
		if err != nil {
			return found, ErrInput
		}
		if real, err = filepath.Abs(real); err != nil {
			return found, err
		}
		err = filepath.WalkDir(real, func(path string, d fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if d == nil || errors.Is(walkErr, fs.ErrNotExist) {
				return nil
			}
			if path != real && strings.HasPrefix(d.Name(), ".") {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			lost := walkErr != nil
			switch {
			case d.IsDir():
				lost = lost || unix.Access(path, unix.R_OK|unix.X_OK) != nil
			case d.Type().IsRegular() && r.Mode != "empty":
				lost = errors.Is(unix.Access(path, unix.R_OK), unix.EACCES)
			}
			if !lost {
				return nil
			}
			if !seen[path] {
				seen[path] = true
				found.Count++
				if found.First == "" {
					found.First = path
				}
			}
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		})
		if err != nil {
			return found, err
		}
	}
	return found, nil
}
