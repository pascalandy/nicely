package client

import "golang.org/x/sys/unix"

// mountPoints lists each mounted volume.
func mountPoints() ([]string, error) {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	volumes := make([]unix.Statfs_t, count)
	if count, err = unix.Getfsstat(volumes, unix.MNT_NOWAIT); err != nil {
		return nil, err
	}
	var points []string
	for _, volume := range volumes[:count] {
		points = append(points, unix.ByteSliceToString(volume.Mntonname[:]))
	}
	return points, nil
}
