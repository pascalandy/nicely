package platform

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OutputListing holds the files of a folder before a tool chooses the names it will write.
// Its map stays private, because an exact lookup misses a file on macOS that the folder lists in another case.
type OutputListing struct {
	dir   string
	files map[string]fs.FileInfo
}

// OutputEntries records possible destinations before a tool chooses the names it will write.
// A nil listing means the folder did not exist.
func OutputEntries(dir string) (*OutputListing, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrPermission) {
		// An unlistable directory may still allow exclusive creation, never replacement.
		if info, e := os.Stat(dir); e == nil && info.IsDir() {
			return &OutputListing{dir: dir}, nil
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	l := &OutputListing{dir: dir, files: make(map[string]fs.FileInfo, len(entries))}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		l.files[l.path(e.Name())] = info
	}
	return l, nil
}

// Keep dir as written. Join would clean symlink/.. into another folder.
func (l *OutputListing) path(name string) string { return strings.TrimSuffix(l.dir, "/") + "/" + name }

// Find returns the file that name selected when the folder was listed, or nil for an absent one.
func (l *OutputListing) Find(name string) fs.FileInfo {
	if l == nil {
		return nil
	}
	return findObserved(l.files, l.path(name))
}

// A file system can ignore case or normalize names, so two spellings may select one file.
// Ask it for the current file, then find the listed name that still selects the same one.
// The caller must still compare the result with Unchanged, which rejects a link made since.
func findObserved(before map[string]fs.FileInfo, path string) fs.FileInfo {
	if info, ok := before[path]; ok {
		return info
	}
	now, err := os.Lstat(path)
	if err != nil {
		return nil
	}
	dir, _ := filepath.Split(path)
	for listed, info := range before {
		if info == nil || !os.SameFile(info, now) {
			continue
		}
		if d, _ := filepath.Split(listed); d != dir && !sameDirectory(d, dir) {
			continue
		}
		if same, err := os.Lstat(listed); err == nil && os.SameFile(same, now) {
			return info
		}
	}
	return nil
}
