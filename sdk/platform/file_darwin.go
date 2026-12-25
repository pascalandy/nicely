package platform

import (
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// flush writes a file's data and metadata to the device: fsync, then
// F_FULLFSYNC, because on macOS fsync alone leaves the data in the drive's
// cache, as Apple's fsync documentation says, and Record format in
// contract.md asks for both.
func flush(f *os.File) error {
	if err := unix.Fsync(int(f.Fd())); err != nil {
		return err
	}
	_, err := unix.FcntlInt(f.Fd(), unix.F_FULLFSYNC, 0)
	return err
}

// changeTime returns when the content or the metadata of a file last changed. Unlike the
// modification time, a program cannot set it with the usual calls.
func changeTime(info fs.FileInfo) syscall.Timespec {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ctimespec
	}
	return syscall.Timespec{}
}
