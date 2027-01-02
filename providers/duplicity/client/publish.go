package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/pascalandy/nicely/sdk/platform"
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
	// The parked tree is removed recursively. Do not cross a mount,
	// including a bind mount of a single file or the destination itself.
	parentMount, err := mountID(filepath.Dir(root), true)
	if err != nil {
		return nil, ErrOccupied
	}
	return snapshotOnMount(root, func(path string) bool {
		current, err := mountID(path, true)
		return err == nil && current == parentMount
	})
}

func snapshotOnMount(root string, onMount func(string) bool) (map[string]treeEntry, error) {
	entries := map[string]treeEntry{}
	seen := directorySet{}
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return ErrOccupied
		}
		info, err := os.Lstat(path)
		if err != nil {
			return ErrOccupied
		}
		if !onMount(path) {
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
		if info.IsDir() && !seen.enter(info) {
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

func sameParkedRoot(before, now fs.FileInfo) bool {
	a, okA := before.Sys().(*syscall.Stat_t)
	b, okB := now.Sys().(*syscall.Stat_t)
	// fileidentity: Parking changes the root directory's ctime. Descendants still require platform.Unchanged.
	return okA && okB && os.SameFile(before, now) && before.Mode() == now.Mode() &&
		before.Size() == now.Size() && before.ModTime().Equal(now.ModTime()) &&
		a.Uid == b.Uid && a.Gid == b.Gid && a.Nlink == b.Nlink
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
		if !ok || was.link != now.link || !platform.Unchanged(was.info, now.info) {
			return false
		}
	}
	return true
}

func (p Plan) checkDestination(ctx context.Context) error {
	if !p.checkParent() {
		return ErrOccupied
	}
	if err := platform.CheckPreparedOutputs(ctx); err != nil {
		if errors.Is(err, platform.ErrOutputChanged) {
			return ErrOccupied
		}
		return err
	}
	return nil
}

func (c Client) publish(ctx context.Context, w *workspace, p Plan, inspect func(string, map[string]treeEntry) bool) error {
	rename := w.move
	if c.renameFn != nil {
		rename = c.renameFn
	}
	stage := filepath.Join(w.path, "result")
	if p.Operation == "restore" && p.checkRepository() != nil {
		return ErrInvalid
	}
	if p.Replace && !inspect(p.Output, p.before) {
		return ErrOccupied
	}
	// Recheck after the entire walk. Once the first move starts, complete
	// publication or roll it back even if cancellation arrives.
	if !w.attached() {
		return ErrOccupied
	}
	if err := p.checkDestination(ctx); err != nil {
		return err
	}
	if !p.Replace {
		err := rename(stage, p.Output)
		if errors.Is(err, fs.ErrExist) {
			return ErrOccupied
		}
		return err
	}
	old := filepath.Join(w.path, "old")
	if err := rename(p.Output, old); err != nil {
		return err
	}
	// A writer could have changed an already visited subtree during inspection.
	pubErr := p.verifyParked(ctx, old)
	if pubErr == nil && !w.attached() {
		pubErr = ErrOccupied
	}
	if pubErr == nil {
		pubErr = p.checkDestination(ctx)
	}
	if pubErr == nil {
		pubErr = rename(stage, p.Output)
		if pubErr == nil {
			return nil
		}
	}
	// Rollback is unconditional, including when cancellation stopped verification.
	if rbErr := rename(old, p.Output); rbErr != nil {
		return &RecoveryError{Backup: w.location(p.before["."].info), Err: errors.Join(pubErr, rbErr)}
	}
	return pubErr
}
