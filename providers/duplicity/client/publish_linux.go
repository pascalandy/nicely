package client

import (
	"os"
	"runtime"
	"strconv"

	"golang.org/x/sys/unix"
)

func moveExclusive(fromDir *os.File, from string, toDir *os.File, to string) error {
	err := unix.Renameat2(int(fromDir.Fd()), from, int(toDir.Fd()), to, unix.RENAME_NOREPLACE)
	runtime.KeepAlive(fromDir)
	runtime.KeepAlive(toDir)
	return err
}

func directoryPath(dir *os.File) string {
	path, _ := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(dir.Fd())))
	runtime.KeepAlive(dir)
	return path
}
