package platform

import (
	"io/fs"
	"os"
	"syscall"
)

// flush writes a file's data and metadata to the device, with fsync.
func flush(f *os.File) error { return f.Sync() }

// changeTime returns when the content or the metadata of a file last changed. Unlike the
// modification time, a program cannot set it with the usual calls.
func changeTime(info fs.FileInfo) syscall.Timespec {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return st.Ctim
	}
	return syscall.Timespec{}
}
