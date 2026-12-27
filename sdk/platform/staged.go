package platform

import (
	"context"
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
	ReplaceLink bool // Replace a generated symbolic link entry itself, never its target.
	Remove      bool // Remove a stale output as part of the same set, without installing a file.
}

func (f StagedFile) check() error {
	if f.Remove {
		if f.Stage != "" || f.Before == nil {
			return fs.ErrInvalid
		}
	} else {
		stage, err := os.Lstat(f.Stage)
		if err != nil {
			return err
		}
		if !stage.Mode().IsRegular() {
			return fs.ErrInvalid
		}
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
	link := (f.Remove || f.ReplaceLink) && f.Before.Mode()&os.ModeSymlink != 0
	if err != nil || !Unchanged(f.Before, now) || !link && !now.Mode().IsRegular() {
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

// A successful link left both names in place.
type linkedSourceError struct{ error }

func (e *linkedSourceError) Unwrap() error { return e.error }

type stageMoves struct {
	lstat        func(string) (fs.FileInfo, error)
	rename, link func(string, string) error
	replace      func(string, string) error
	remove       func(string) error
	prepared     *preparedOutputs
}

func (m stageMoves) cleanup(path string) error {
	remove := m.remove
	if remove == nil {
		remove = os.Remove
	}
	err := remove(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if m.prepared == nil {
		return err
	}
	m.prepared.record(path)
	return nil
}

func (m stageMoves) moveNew(from, to string) error {
	err := m.rename(from, to)
	if err == nil {
		return nil
	}
	if errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) {
		if err = m.link(from, to); err == nil {
			if err := m.cleanup(from); err != nil {
				return &linkedSourceError{err}
			}
			return nil
		}
		// vfat and FUSE without a link operation report EPERM. Exclusive creation still checks directory permissions.
		if errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOSYS) {
			linkErr := err
			if err = m.moveReserved(from, to); err == nil {
				return nil
			}
			err = errors.Join(err, linkErr)
		}
	}
	if errors.Is(err, fs.ErrExist) {
		err = errors.Join(err, ErrOutputChanged)
	}
	return &os.PathError{Op: "publish", Path: to, Err: err}
}

// PublishStaged commits files already verified by their producer. The caller cleans up the stages.
// For a set, keep the originals until all moves succeed. Rollback cannot undo a subsequent writer's change.
// Honor cancellation up to the first move. Once started, finish the set or roll it back.
func PublishStaged(ctx context.Context, files ...StagedFile) error {
	p, _ := ctx.Value(outputKey{}).(*preparedOutputs)
	return (stageMoves{rename: renameExclusive, link: os.Link, prepared: p}).publish(ctx, files)
}

func (ops stageMoves) publish(ctx context.Context, files []StagedFile) error {
	seen := make(map[string]bool, len(files))
	for _, f := range files {
		path, err := entryPath(f.Path)
		if err != nil {
			return err
		}
		if seen[path] {
			return &os.PathError{Op: "publish", Path: f.Path, Err: fs.ErrInvalid}
		}
		seen[path] = true
		if !f.Remove {
			source, err := entryPath(f.Stage)
			if err != nil {
				return err
			}
			if seen[source] {
				return &os.PathError{Op: "publish", Path: f.Stage, Err: fs.ErrInvalid}
			}
			seen[source] = true
		}
		if err := ops.prepared.check(f, path); err != nil {
			return err
		}
		if err := f.check(); err != nil {
			return err
		}
	}
	if err := ops.prepared.checkRequests(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 1 && !files[0].Remove {
		f := files[0]
		if f.Before != nil {
			replace := ops.replace
			if replace == nil {
				replace = os.Rename
			}
			return replace(f.Stage, f.Path)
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
		var recovery *RecoveryError
		if errors.As(cause, &recovery) {
			saved = append(saved, recovery.Backups...)
		}
		for _, m := range slices.Backward(done) {
			if m.installed != nil {
				if now, err := os.Lstat(m.path); err == nil && Unchanged(m.installed, now) {
					cause = errors.Join(cause, os.Remove(m.path))
				}
			}
			if m.backup != "" {
				// A failed command cannot return a success warning about a retained backup.
				restore := ops
				restore.prepared = nil
				if err := restore.moveNew(m.backup, m.path); err != nil {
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
		var staged fs.FileInfo
		if !f.Remove {
			var err error
			staged, err = os.Lstat(f.Stage)
			if err != nil {
				return rollback(err)
			}
		}
		if i == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		if f.Before != nil {
			dir, base := filepath.Split(f.Path)
			m.backup = dir + ".ncly-backup-" + rand.Text() + "-" + base[:min(200, len(base))]
			// Unlinking the original is part of the move, never optional cleanup.
			backupOps := ops
			backupOps.prepared = nil
			if err := backupOps.moveNew(f.Path, m.backup); err != nil {
				if errors.As(err, new(*linkedSourceError)) {
					return rollback(&RecoveryError{Backups: []string{m.backup}, cause: err})
				}
				return rollback(err)
			}
			for j := i + 1; j < len(files); j++ {
				next := &files[j]
				next.Before = AfterReplace(next.Path, next.Before, f.Before)
			}
		}
		done = append(done, m)
		if f.Remove {
			continue
		}
		if err := ops.moveNew(f.Stage, f.Path); err != nil {
			return rollback(err)
		}
		// Rename changes ctime. Refresh it only for the inode observed in the private stage.
		done[len(done)-1].installed = AfterReplace(f.Path, staged, staged)
	}
	var cleanup error
	for _, m := range done {
		if m.backup != "" {
			cleanup = errors.Join(cleanup, ops.cleanup(m.backup))
		}
	}
	return cleanup
}

// OutputEntries records possible destinations before a tool chooses the names it will write.
// A nil map means the folder did not exist.
func OutputEntries(dir string) (map[string]fs.FileInfo, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrPermission) {
		// An unlistable directory may still allow exclusive creation, never replacement.
		if info, e := os.Stat(dir); e == nil && info.IsDir() {
			return map[string]fs.FileInfo{}, nil
		}
	}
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
