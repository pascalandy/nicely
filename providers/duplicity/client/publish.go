package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"golang.org/x/sys/unix"
)

type treeEntry struct {
	info fs.FileInfo
	link string
}

func snapshotTree(root string) (map[string]treeEntry, error) {
	rootInfo, err := os.Lstat(root)
	if err != nil || rootInfo.Mode().Type() != fs.ModeDir {
		return nil, ErrOccupied
	}
	entries := map[string]treeEntry{}
	err = filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return ErrOccupied
		}
		info, err := os.Lstat(path)
		if err != nil {
			return ErrOccupied
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return ErrOccupied
		}
		if rel == "." && info.Mode().Type() != fs.ModeDir {
			return ErrOccupied
		}
		modeType := info.Mode().Type()
		if modeType != fs.ModeDir && !info.Mode().IsRegular() && modeType != fs.ModeSymlink {
			return ErrOccupied
		}
		var link string
		if modeType == fs.ModeSymlink {
			link, err = os.Readlink(path)
			if err != nil {
				return ErrOccupied
			}
		}
		entries[rel] = treeEntry{info: info, link: link}
		return nil
	})
	if err != nil {
		return nil, ErrOccupied
	}
	return entries, nil
}

func treeUnchanged(root string, before map[string]treeEntry) bool {
	if len(before) == 0 {
		return false
	}
	current, err := snapshotTree(root)
	if err != nil || len(current) != len(before) {
		return false
	}
	for rel, was := range before {
		now, ok := current[rel]
		if !ok || !platform.Unchanged(was.info, now.info) || was.link != now.link {
			return false
		}
	}
	return true
}

func (c Client) rename() func(string, string) error {
	if c.renameFn != nil {
		return c.renameFn
	}
	// stagedreplace: Replacement is authorized, verified unchanged across the destination tree, and rolled back or preserved on failure.
	return unix.Rename
}

func cleanWorkExceptOld(work string) {
	entries, err := os.ReadDir(work)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.Name() == "old" {
			continue
		}
		_ = os.RemoveAll(filepath.Join(work, e.Name()))
	}
}

func publishWithRename(stage, work string, p Plan, rename func(string, string) error) error {
	if !p.Replace {
		if err := os.Mkdir(p.Output, 0o700); errors.Is(err, fs.ErrExist) {
			return ErrOccupied
		} else if err != nil {
			return err
		}
		if err := rename(stage, p.Output); err != nil {
			_ = os.Remove(p.Output)
			return err
		}
		return nil
	}
	if !treeUnchanged(p.Output, p.before) {
		return ErrOccupied
	}
	old := filepath.Join(work, "old")
	if err := rename(p.Output, old); err != nil {
		return err
	}
	if pubErr := rename(stage, p.Output); pubErr != nil {
		if rbErr := rename(old, p.Output); rbErr != nil {
			cleanWorkExceptOld(work)
			return &RecoveryError{Backup: old, Err: errors.Join(pubErr, rbErr)}
		}
		return pubErr
	}
	return nil
}
