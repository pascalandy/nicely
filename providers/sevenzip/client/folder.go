package client

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"slices"
)

// inFolder gives produce a private folder inside folder, then publishes the names that produce returns, parents first.
// It creates folder when it is missing. A failure takes back each file and folder that this call published.
// os.Root keeps each write inside folder, even through a link that was there before.
func inFolder(folder string, produce func(stage string) ([]string, error)) (err error) {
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
	defer func() { _ = root.RemoveAll(stage) }()
	names, err := produce(folder + "/" + stage)
	if err != nil {
		return err
	}
	var published []string
	for _, name := range names {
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
	return nil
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
