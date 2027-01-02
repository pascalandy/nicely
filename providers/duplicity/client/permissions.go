package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"syscall"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Duplicity can restore group and other permissions even under umask 077.
// Walk from the open result directory and change only the file we inspected.
func privateTree(ctx context.Context, result *os.Root) error {
	return fs.WalkDir(result.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return errFailed
		}
		mode := info.Mode().Perm() & 0o700
		if info.Mode()&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky) == mode {
			return nil
		}
		f, err := result.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		now, err := f.Stat()
		if err != nil || !platform.Unchanged(info, now) || now.Mode().IsRegular() && platform.HasLinks(now) {
			return errors.Join(errFailed, f.Close())
		}
		return errors.Join(f.Chmod(mode), f.Close())
	})
}
