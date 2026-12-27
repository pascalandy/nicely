package client

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/BurntSushi/toml"
)

// Even a preview opens notebook.db. Only stage validated configuration and
// template contents. An empty destination performs the same checks without writes.
func prepare(src, dest string, templates bool) error {
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	db, _ := root.Stat(".zk/notebook.db")
	config, err := regular(root, ".zk/config.toml", db)
	if err != nil {
		return err
	}
	defer func() { _ = config.Close() }()
	data, err := io.ReadAll(config)
	if err != nil {
		return err
	}
	var settings map[string]any
	if err = toml.Unmarshal(data, &settings); err != nil {
		return err
	}
	if !templates {
		return nil
	}
	if dest != "" {
		if err = os.Mkdir(dest+"/.zk", 0o700); err != nil {
			return err
		}
		if err = os.WriteFile(dest+"/.zk/config.toml", data, 0o600); err != nil {
			return err
		}
	}
	const name = ".zk/templates"
	info, err := root.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return os.ErrInvalid
	}
	return fs.WalkDir(root.FS(), name, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dest, path)
		if entry.IsDir() {
			if dest == "" {
				return nil
			}
			return os.Mkdir(target, 0o700)
		}
		file, err := regular(root, path, db)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		if dest == "" {
			return nil
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, file)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		return closeErr
	})
}

// Check the opened descriptor so a link cannot redirect a later read.
func regular(root *os.Root, path string, db os.FileInfo) (*os.File, error) {
	// Reject database aliases and special files before opening them.
	info, err := root.Stat(path)
	if err != nil || !info.Mode().IsRegular() || (db != nil && os.SameFile(info, db)) {
		return nil, os.ErrInvalid
	}
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = file.Close()
		return nil, os.ErrInvalid
	}
	return file, nil
}
