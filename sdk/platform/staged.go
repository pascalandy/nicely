package platform

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// StagedFile pairs a verified private file with the destination the caller authorized before processing.
// Before is nil for a new file, even with --force.
type StagedFile struct {
	Stage, Path string
	Before      fs.FileInfo
}

func (f StagedFile) check() error {
	stage, err := os.Lstat(f.Stage)
	if err != nil {
		return err
	}
	if !stage.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	now, err := os.Lstat(f.Path)
	if f.Before == nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return &os.PathError{Op: "publish", Path: f.Path, Err: fs.ErrExist}
	}
	if err != nil || !now.Mode().IsRegular() || !Unchanged(f.Before, now) {
		return &os.PathError{Op: "replace", Path: f.Path, Err: ErrOutputChanged}
	}
	return nil
}

// PublishStaged commits files already verified by their producer. The caller cleans up the stages.
// For a set, keep the originals until all moves succeed. Rollback cannot undo a subsequent writer's change.
func PublishStaged(files ...StagedFile) error {
	for _, f := range files {
		if err := f.check(); err != nil {
			return err
		}
	}
	if len(files) == 1 {
		f := files[0]
		if f.Before != nil {
			return os.Rename(f.Stage, f.Path)
		}
		return installNew(f)
	}
	files = slices.Clone(files)
	type move struct {
		path, backup string
		installed    fs.FileInfo
	}
	var done []move
	rollback := func() {
		for _, m := range slices.Backward(done) {
			if m.installed != nil {
				now, err := os.Lstat(m.path)
				if err != nil || !Unchanged(m.installed, now) {
					continue
				}
				if os.Remove(m.path) != nil {
					continue
				}
			}
			if m.backup != "" && os.Link(m.backup, m.path) == nil {
				_ = os.Remove(m.backup)
			}
		}
	}
	for i, f := range files {
		if err := f.check(); err != nil {
			rollback()
			return err
		}
		m := move{path: f.Path}
		if f.Before != nil {
			dir, _ := filepath.Split(f.Stage)
			m.backup = dir + ".ncly-backup-" + rand.Text()
			if err := os.Rename(f.Path, m.backup); err != nil {
				rollback()
				return err
			}
		}
		done = append(done, m)
		if err := installNew(f); err != nil {
			rollback()
			return err
		}
		installed, err := os.Lstat(f.Path)
		if err != nil {
			rollback()
			return err
		}
		done[len(done)-1].installed = installed
		if f.Before != nil {
			for j := i + 1; j < len(files); j++ {
				next := &files[j]
				next.Before = AfterReplace(next.Path, next.Before, f.Before)
			}
		}
	}
	for _, m := range done {
		if m.backup != "" {
			_ = os.Remove(m.backup)
		}
	}
	return nil
}

func installNew(f StagedFile) error {
	if err := os.Link(f.Stage, f.Path); err != nil {
		return err
	}
	_ = os.Remove(f.Stage)
	return nil
}

// OutputEntries records possible destinations before a tool chooses the names it will write.
// A nil map means the folder did not exist.
func OutputEntries(dir string) (map[string]fs.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	before := make(map[string]fs.FileInfo, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		before[e.Name()] = info
	}
	return before, nil
}
