package platform

import (
	"context"
	"io/fs"
	"os"
	"syscall"
)

// HasLinks reports whether replacing one name may affect another observation.
func HasLinks(info fs.FileInfo) bool {
	if info == nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || st.Nlink > 1
}

// OutputTree records files and link entries before probing an archive whose names
// are still unknown. Never authorize replacement of a path missing from the listing.
// An unreadable subtree therefore cannot grant permission to replace any file.
func OutputTree(ctx context.Context, dir string) *OutputListing {
	before := &OutputListing{dir: dir, files: make(map[string]fs.FileInfo)}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return before
	}
	defer func() { _ = root.Close() }()
	_ = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err == nil && !d.IsDir() {
			if info, e := d.Info(); e == nil {
				before.files[before.path(path)] = info
			}
		}
		return nil
	})
	return before
}
