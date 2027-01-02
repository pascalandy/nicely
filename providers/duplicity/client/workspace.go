package client

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Keep both sides of each exclusive move open until cleanup finishes.
// Absolute paths are only for the child, inspection and verified diagnostics.
type workspace struct {
	parent, work      *os.Root
	parentFD, workFD  *os.File
	path, destination string
}

func newWorkspace(parent, destination string) (*workspace, error) {
	if parent == "" {
		var err error
		parent, err = filepath.EvalSymlinks(os.TempDir())
		if err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	name := ".ncly-duplicity-" + rand.Text()
	w := &workspace{parent: root, path: filepath.Join(parent, name), destination: destination}
	if w.parentFD, err = root.Open("."); err != nil {
		w.close()
		return nil, err
	}
	if err = root.Mkdir(name, 0o700); err != nil {
		w.close()
		return nil, err
	}
	w.work, err = root.OpenRoot(name)
	if err == nil {
		w.workFD, err = w.work.Open(".")
	}
	if err != nil || !w.attached() {
		// Without a verified handle the name could refer to a different entry.
		w.close()
		return nil, ErrOccupied
	}
	return w, nil
}

func (w *workspace) close() {
	if w.workFD != nil {
		_ = w.workFD.Close()
	}
	if w.work != nil {
		_ = w.work.Close()
	}
	if w.parentFD != nil {
		_ = w.parentFD.Close()
	}
	_ = w.parent.Close()
}

func namesOpenDir(path string, dir *os.File) bool {
	want, err := dir.Stat()
	if err != nil {
		return false
	}
	got, err := os.Lstat(path)
	return err == nil && os.SameFile(want, got)
}

func (w *workspace) attached() bool {
	return namesOpenDir(filepath.Dir(w.path), w.parentFD) && namesOpenDir(w.path, w.workFD)
}

func (w *workspace) move(from, to string) error {
	if from == w.destination {
		return moveExclusive(w.parentFD, filepath.Base(from), w.workFD, filepath.Base(to))
	}
	return moveExclusive(w.workFD, filepath.Base(from), w.parentFD, filepath.Base(to))
}

// Find the current name after a parent rename. Never report a path whose
// directory entry no longer identifies the original.
func (w *workspace) location(original fs.FileInfo) string {
	path := w.path
	if !namesOpenDir(path, w.workFD) {
		path = directoryPath(w.workFD)
		if !filepath.IsAbs(path) || !namesOpenDir(path, w.workFD) {
			return ""
		}
	}
	if original == nil {
		return path
	}
	old := filepath.Join(path, "old")
	info, err := os.Lstat(old)
	if err != nil || !os.SameFile(original, info) {
		return ""
	}
	return old
}

func (w *workspace) finish(result *Result, runErr error, original fs.FileInfo) {
	defer w.close()
	var recovery *RecoveryError
	keep := errors.As(runErr, &recovery)
	entries, err := fs.ReadDir(w.work.FS(), ".")
	for _, entry := range entries {
		if keep && entry.Name() == "old" {
			continue
		}
		if e := w.work.RemoveAll(entry.Name()); e != nil {
			err = e
		}
	}
	if keep {
		recovery.Backup = w.location(original)
		return
	}
	name := filepath.Base(w.path)
	if err == nil {
		info, statErr := w.parent.Lstat(name)
		current, fdErr := w.workFD.Stat()
		if statErr != nil || fdErr != nil || !os.SameFile(info, current) {
			err = ErrOccupied
		} else {
			err = w.parent.Remove(name)
		}
	}
	if err != nil && runErr == nil {
		result.CleanupFailed = true
		result.Leftover = w.location(original)
		if result.Leftover == "" {
			result.Leftover = w.location(nil)
		}
	}
}
