package client

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// A bind mount shares device and inode numbers with its original location.
func mountID(path string, noFollow bool) (uint64, error) {
	flags := unix.AT_NO_AUTOMOUNT
	if noFollow {
		flags |= unix.AT_SYMLINK_NOFOLLOW
	}
	var st unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, flags, unix.STATX_MNT_ID, &st); err != nil || st.Mask&unix.STATX_MNT_ID == 0 {
		return 0, ErrInvalid
	}
	return st.Mnt_id, nil
}

func canSkipSourceWalk(source, parent string) bool {
	src, err := mountID(source, true)
	if err != nil {
		return false
	}
	dst, err := mountID(parent, true)
	if err != nil {
		return false
	}
	data, err := os.ReadFile("/proc/self/mountinfo")
	return err == nil && sameMountTree(string(data), source, src, dst)
}

// If the source contains a mount, the destination may be reachable through
// it. Check direct child mounts by directory identity, independent of spelling.
func sameMountTree(table, source string, id, parentID uint64) bool {
	if id != parentID {
		return false
	}
	info, err := os.Stat(source)
	if err != nil {
		return false
	}
	want := strconv.FormatUint(id, 10)
	found := false
	for line := range strings.Lines(table) {
		fields := strings.SplitN(line, " ", 6)
		if len(fields) < 6 {
			return false
		}
		if fields[0] == want {
			found = true
			continue
		}
		if fields[1] != want {
			continue
		}
		point := fields[4]
		if !strings.HasPrefix(point, "/") || strings.Contains(point, "\\") {
			return false
		}
		if checkAncestors(filepath.Dir(point), info) != nil {
			return false
		}
	}
	return found
}
