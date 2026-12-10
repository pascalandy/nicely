package client

import (
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
)

func copyPDF(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	if closed := target.Close(); err == nil {
		err = closed
	}
	return err
}

func fileDigest(path string) ([32]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return [32]byte{}, err
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return [32]byte{}, err
	}
	return [32]byte(hash.Sum(nil)), nil
}

func publishFile(from, to string, force bool) (bool, error) {
	if err := os.Chmod(from, 0o600); err != nil {
		return false, err
	}
	if force {
		old, oldErr := fileDigest(to)
		fresh, err := fileDigest(from)
		if err != nil {
			return false, err
		}
		if oldErr == nil && old == fresh {
			return false, nil
		}
		if oldErr != nil && !os.IsNotExist(oldErr) {
			return false, oldErr
		}
		if err := os.Rename(from, to); err != nil {
			return false, err
		}
	} else if err := os.Link(from, to); err != nil {
		return false, err
	}
	return true, nil
}

// privateFiles preserves private permissions when publishing a grouped result.
func privateFiles(root string) error {
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if entry.IsDir() {
			mode = 0o700
		}
		return os.Chmod(path, mode)
	})
}
