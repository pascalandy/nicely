package client

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func mountID(path string, noFollow bool) (unix.Fsid, error) {
	if noFollow {
		info, err := os.Lstat(path)
		if err != nil {
			return unix.Fsid{}, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			path = filepath.Dir(path)
		}
	}
	var volume unix.Statfs_t
	err := unix.Statfs(path, &volume)
	return volume.Fsid, err
}

func canSkipSourceWalk(_, _ string) bool { return false }
