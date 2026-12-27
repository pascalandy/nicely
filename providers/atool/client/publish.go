package client

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

// publish moves each item to its place, and never replaces a file. On a conflict it takes every item back.
func publish(trees []unpacked, items []string, folder string, creates bool) (err error) {
	var moved [][2]string
	made := false
	defer func() {
		if err == nil {
			return
		}
		for _, m := range slices.Backward(moved) {
			// A rename between two hard links of one file does nothing, so a file that kept its first name is removed.
			if _, err := os.Lstat(m[0]); err == nil {
				_ = os.Remove(m[1])
			} else {
				// Only a folder left its first name. Its move needs the right to write in it.
				_ = os.Chmod(m[1], 0o700)
				// stagedreplace: Rollback returns a directory to its vacated private staging name.
				_ = os.Rename(m[1], m[0])
			}
		}
		if made {
			_ = os.Remove(folder)
		}
	}()
	// Each mode is set inside the private folder, so no other user opens an item before it.
	var top []member
	for _, t := range trees {
		top = append(top, t.top()...)
		for _, m := range slices.Backward(t.members) {
			if m.kind == KindLink {
				continue
			}
			mode := m.mode
			if m.kind == KindFolder && !strings.Contains(m.name, "/") {
				// The move of a folder needs the right to write in it.
				mode |= 0o700
			}
			if err := os.Chmod(m.path, mode); err != nil {
				return err
			}
		}
	}
	if creates {
		if err := os.Mkdir(folder, 0o777); err != nil {
			return mapRace(folder, err)
		}
		made = true
	}
	for i, m := range top {
		dst := items[i]
		if m.kind == KindFolder {
			// rename(2) replaces only an empty folder, so the new one holds the place.
			if err := os.Mkdir(dst, 0o700); err != nil {
				return mapRace(dst, err)
			}
			// stagedreplace: The preceding exclusive mkdir reserves the empty destination directory.
			if err := unix.Rename(m.path, dst); err != nil {
				_ = os.Remove(dst)
				return mapRace(dst, err)
			}
		} else {
			// A hard link fails on an existing name, so no other writer loses its file.
			if err := unix.Linkat(unix.AT_FDCWD, m.path, unix.AT_FDCWD, dst, 0); err != nil {
				return mapRace(dst, err)
			}
		}
		moved = append(moved, [2]string{m.path, dst})
		if m.kind == KindFolder && m.mode&0o700 != 0o700 {
			if err := os.Chmod(dst, m.mode); err != nil {
				return err
			}
		}
	}
	return nil
}

// mapRace maps a failure after the checks: a path that is taken now was free before.
func mapRace(path string, err error) error {
	if errors.Is(err, fs.ErrExist) || errors.Is(err, unix.ENOTEMPTY) {
		return fail(CodeOutputConflict, "output_conflict", path)
	}
	return err
}
