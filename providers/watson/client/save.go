package client

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/pascalandy/nicely/sdk/platform"
)

// save replaces files of the user, unless another program changed one of them since the call read it.
func save(before, after *snapshot, changed []string) error {
	// A new file is only for its owner, as Watson makes it. A replaced file keeps its mode.
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	if !before.exists {
		if err := platform.MkdirAll(before.folder, 0o700); err != nil {
			return fileError(before.folder, CodeFolderNotFound, err)
		}
	}
	for _, name := range []string{framesFile, stateFile} {
		if err := unchanged(before, name); err != nil {
			return err
		}
	}
	for _, name := range changed {
		path, exists := before.folder+"/"+name, before.raw[name] != nil
		if exists {
			// A file of a synced folder is often a link. Replace the file, and keep the link.
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				return fileError(path, CodeDataChanged, err)
			}
			path = real
		}
		want := after.raw[name]
		_, err := platform.FileOutput{Path: path, Replace: exists}.Publish(
			func(stage string) error { return os.WriteFile(stage, want, 0o600) },
			func(r io.Reader) error {
				got, err := io.ReadAll(r)
				if err == nil && !bytes.Equal(got, want) {
					err = errors.New("the staged file differs from the result")
				}
				if err == nil {
					err = unchanged(before, name)
				}
				return err
			})
		var refused *SubjectError
		if errors.As(err, &refused) {
			return refused
		}
		if err != nil {
			return fileError(path, CodeDataChanged, err)
		}
	}
	return nil
}

func unchanged(before *snapshot, name string) error {
	path := before.folder + "/" + name
	now, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		now, err = nil, nil
	}
	if err != nil {
		return fileError(path, CodeDataChanged, err)
	}
	if (now == nil) != (before.raw[name] == nil) || !bytes.Equal(now, before.raw[name]) {
		return &SubjectError{Code: CodeDataChanged, Subject: path}
	}
	return nil
}
