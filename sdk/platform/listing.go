package platform

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// StageEntries lists the files that a tool wrote in a private folder. On a volume without extended attributes,
// such as exFAT, macOS keeps those of "name" in a "._name" file that the tool never wrote. It is left out.
func StageEntries(dir string) ([]fs.DirEntry, error) {
	return stageEntries(dir, addsCompanions)
}

func stageEntries(dir string, companions func(string) bool) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || !companions(dir) {
		return entries, err
	}
	names := make(map[string]bool, len(entries))
	for _, e := range entries {
		names[e.Name()] = true
	}
	// A companion needs its file beside it and the AppleDouble signature. Any other "._name" stays listed.
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		name, ok := strings.CutPrefix(e.Name(), "._")
		return ok && names[name] && e.Type().IsRegular() && isAppleDouble(strings.TrimSuffix(dir, "/")+"/"+e.Name())
	}), nil
}

// macOS starts each companion with the signature, version 2, its own name, then two entries, the Finder information first.
const companionHeader = "\x00\x05\x16\x07\x00\x02\x00\x00Mac OS X        \x00\x02\x00\x00\x00\x09"

func isAppleDouble(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	header := make([]byte, len(companionHeader))
	_, err = io.ReadFull(f, header)
	return err == nil && string(header) == companionHeader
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
