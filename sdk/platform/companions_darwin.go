package platform

import "golang.org/x/sys/unix"

// addsCompanions reports a volume where macOS can store extended attributes in "._name" files.
// APFS and HFS+ store them with the file, so a "._name" there comes from the tool.
func addsCompanions(dir string) bool {
	var volume unix.Statfs_t
	if err := unix.Statfs(dir, &volume); err != nil {
		return false
	}
	kind := unix.ByteSliceToString(volume.Fstypename[:])
	return kind != "apfs" && kind != "hfs"
}
