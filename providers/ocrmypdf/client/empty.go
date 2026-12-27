package client

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"golang.org/x/sys/unix"
)

// FileOutput.Publish requires nonempty data. A verified empty transcript
// needs no copy, but still needs a private inode and atomic publication.
func publishEmpty(out platform.FileOutput) error {
	dir, name := filepath.Split(out.Path)
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = parent.Close() }()
	stat := func(s *unix.Stat_t) error { return unix.Fstatat(int(parent.Fd()), name, s, unix.AT_SYMLINK_NOFOLLOW) }
	var old unix.Stat_t
	err = stat(&old)
	replace := err == nil
	if replace && (!out.Replace || old.Mode&unix.S_IFMT != unix.S_IFREG) {
		return ErrConflict
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	stage := ".ncly-" + rand.Text()
	if err := root.Mkdir(stage, 0o700); err != nil {
		return err
	}
	defer func() { _ = root.RemoveAll(stage) }()
	tmp := stage + "/empty"
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}
	if replace {
		err = file.Chmod(fs.FileMode(old.Mode) & 0o777)
	}
	info, statErr := file.Stat()
	closeErr := file.Close()
	if err = errors.Join(err, statErr, closeErr); err != nil {
		return err
	}
	current, err := root.Lstat(tmp)
	if err != nil || !os.SameFile(info, current) || current.Size() != 0 {
		return fs.ErrInvalid
	}
	if !replace {
		err = root.Link(tmp, name)
		if errors.Is(err, fs.ErrExist) {
			return ErrConflict
		}
		return err
	}
	var now unix.Stat_t
	if stat(&now) != nil || old.Dev != now.Dev || old.Ino != now.Ino || old.Mode != now.Mode ||
		old.Size != now.Size || old.Mtim != now.Mtim || old.Ctim != now.Ctim {
		return ErrConflict
	}
	// stagedreplace: Check both pre-probe destinations before publishing, then compare the anchored stat including change time.
	return root.Rename(tmp, name)
}
