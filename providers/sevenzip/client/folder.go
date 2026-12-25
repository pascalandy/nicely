package client

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// inFolder gives produce a private folder inside folder, then publishes the names that produce returns, parents first.
// It creates folder when it is missing. A failure takes back each file and folder that this call published.
// os.Root keeps each write inside folder, even through a link that was there before.
func inFolder(folder string, produce func(stage string) (content, error)) (err error) {
	made := false
	if err := os.Mkdir(folder, 0o777); err == nil {
		made = true
	} else if !errors.Is(err, fs.ErrExist) {
		return outputError(folder, err)
	}
	defer func() {
		if made && err != nil {
			_ = os.Remove(folder)
		}
	}()
	root, err := os.OpenRoot(folder)
	if err != nil {
		return outputError(folder, err)
	}
	defer func() { _ = root.Close() }()
	stage := ".ncly-" + rand.Text()
	if err := root.Mkdir(stage, 0o700); err != nil {
		return outputError(folder, err)
	}
	// 7z reads a path with "link/.." or a double slash in another way than the system.
	real, err := filepath.EvalSymlinks(folder)
	if err != nil {
		_ = root.Remove(stage)
		return outputError(folder, err)
	}
	private := platform.FileArg(real) + "/" + stage
	defer func() {
		unlock(private)
		_ = root.RemoveAll(stage)
	}()
	got, err := produce(private)
	if err != nil {
		return err
	}
	folder = strings.TrimSuffix(folder, "/")
	var published []string
	for _, name := range got.names {
		created, err := publishName(root, stage, name)
		if err != nil {
			for _, name := range slices.Backward(published) {
				_ = root.Remove(name)
			}
			if errors.Is(err, fs.ErrExist) {
				return fail(CodeOutputExists, folder+"/"+name)
			}
			return outputError(folder+"/"+name, err)
		}
		if created {
			published = append(published, name)
		}
	}
	// A folder gets its mode and its time last, children first, because it may refuse writes.
	for _, name := range slices.Backward(published) {
		if info, ok := got.folders[name]; ok {
			if err := finish(root, name, info); err != nil {
				return outputError(folder+"/"+name, err)
			}
		}
	}
	return nil
}

// finish gives a new folder the mode and the time of the archive. The umask of the caller still applies.
func finish(root *os.Root, name string, info fs.FileInfo) error {
	made, err := root.Stat(name)
	if err != nil {
		return err
	}
	return errors.Join(root.Chmod(name, made.Mode().Perm()&info.Mode().Perm()), root.Chtimes(name, info.ModTime(), info.ModTime()))
}

// walk visits what the private folder holds, by its path below that folder.
// fs.WalkDir on os.DirFS would refuse a folder name that is no UTF-8, which an old archive can hold.
func walk(stage string, visit func(rel string, d fs.DirEntry, err error) error) error {
	return filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		rel, relErr := filepath.Rel(stage, path)
		return visit(rel, d, errors.Join(err, relErr))
	})
}

// unlock returns the folders below stage as they were, and opens each one, so that the caller can read and remove its content.
func unlock(stage string) map[string]fs.FileInfo {
	folders := map[string]fs.FileInfo{}
	_ = walk(stage, func(rel string, d fs.DirEntry, err error) error {
		if err != nil || rel == "." || !d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			folders[rel] = info
			_ = os.Chmod(stage+"/"+rel, 0o700) //nolint:gosec // A folder needs its execute bit.
		}
		return nil
	})
	return folders
}

// publishName moves one name out of the stage. A link fails on an occupied name, so no file is ever replaced.
func publishName(root *os.Root, stage, name string) (bool, error) {
	from := stage + "/" + name
	info, err := root.Lstat(from)
	if err != nil {
		return false, err
	}
	switch info.Mode().Type() {
	case fs.ModeDir:
		if old, err := root.Stat(name); err == nil && old.IsDir() {
			return false, nil
		}
		return true, root.Mkdir(name, 0o777)
	case fs.ModeSymlink:
		to, err := root.Readlink(from)
		if err != nil {
			return false, err
		}
		return true, root.Symlink(to, name)
	}
	return true, root.Link(from, name)
}
