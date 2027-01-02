package client

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

func moveExclusive(fromDir *os.File, from string, toDir *os.File, to string) error {
	err := unix.RenameatxNp(int(fromDir.Fd()), from, int(toDir.Fd()), to, unix.RENAME_EXCL)
	runtime.KeepAlive(fromDir)
	runtime.KeepAlive(toDir)
	return err
}

func directoryPath(dir *os.File) string {
	var path [unix.PathMax]byte
	_, _, errno := unix.Syscall(unix.SYS_FCNTL, dir.Fd(), unix.F_GETPATH, uintptr(unsafe.Pointer(&path[0])))
	runtime.KeepAlive(dir)
	if errno != 0 {
		return ""
	}
	return unix.ByteSliceToString(path[:])
}
