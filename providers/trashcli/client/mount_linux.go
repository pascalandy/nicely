package client

import "golang.org/x/sys/unix"

// mountOf names the mount that shows a path. root is true at a mount point.
// A bind mount keeps the device of its source, so the device alone does not find it.
func mountOf(path string) (mount, error) {
	var st unix.Statx_t
	if err := unix.Statx(unix.AT_FDCWD, path, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_MNT_ID, &st); err != nil {
		return mount{}, err
	}
	return mount{id: st.Mnt_id, root: st.Attributes&unix.STATX_ATTR_MOUNT_ROOT != 0}, nil
}
