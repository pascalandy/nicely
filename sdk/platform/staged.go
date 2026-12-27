package platform

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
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
		return &os.PathError{Op: "publish", Path: f.Path, Err: errors.Join(fs.ErrExist, ErrOutputChanged)}
	}
	if err != nil || !now.Mode().IsRegular() || !Unchanged(f.Before, now) {
		return &os.PathError{Op: "replace", Path: f.Path, Err: ErrOutputChanged}
	}
	return nil
}

// RecoveryError names every original that a failed publication could not put back.
type RecoveryError struct {
	Backups []string
	cause   error
}

func (e *RecoveryError) Error() string {
	return fmt.Sprintf("%v; originals saved at %q", e.cause, e.Backups)
}

func (e *RecoveryError) Unwrap() error { return e.cause }

type stageMoves struct {
	rename, link func(string, string) error
}

func (m stageMoves) moveNew(from, to string) error {
	err := m.rename(from, to)
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
		if err = m.link(from, to); err == nil {
			_ = os.Remove(from)
			return nil
		}
	}
	if errors.Is(err, fs.ErrExist) {
		err = errors.Join(err, ErrOutputChanged)
	}
	return &os.PathError{Op: "publish", Path: to, Err: err}
}

// PublishStaged commits files already verified by their producer. The caller cleans up the stages.
// For a set, keep the originals until all moves succeed. Rollback cannot undo a subsequent writer's change.
func PublishStaged(files ...StagedFile) error {
	return (stageMoves{rename: renameExclusive, link: os.Link}).publish(files)
}

func (ops stageMoves) publish(files []StagedFile) error {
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
		return ops.moveNew(f.Stage, f.Path)
	}
	files = slices.Clone(files)
	type move struct {
		path, backup string
		installed    fs.FileInfo
	}
	var done []move
	rollback := func(cause error) error {
		var saved []string
		for _, m := range slices.Backward(done) {
			if m.installed != nil {
				if now, err := os.Lstat(m.path); err == nil && Unchanged(m.installed, now) {
					_ = os.Remove(m.path)
				}
			}
			if m.backup != "" {
				if err := ops.moveNew(m.backup, m.path); err != nil {
					saved = append(saved, m.backup)
					cause = errors.Join(cause, err)
				}
			}
		}
		if len(saved) > 0 {
			return &RecoveryError{Backups: saved, cause: cause}
		}
		return cause
	}
	for i, f := range files {
		if err := f.check(); err != nil {
			return rollback(err)
		}
		m := move{path: f.Path}
		if f.Before != nil {
			dir, _ := filepath.Split(f.Path)
			m.backup = dir + ".ncly-backup-" + rand.Text()
			if err := ops.moveNew(f.Path, m.backup); err != nil {
				return rollback(err)
			}
		}
		done = append(done, m)
		if err := ops.moveNew(f.Stage, f.Path); err != nil {
			return rollback(err)
		}
		installed, err := os.Lstat(f.Path)
		if err != nil {
			return rollback(err)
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
