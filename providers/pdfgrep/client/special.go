package client

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// special finds a pipe, a socket, or a device that pdfgrep could open in a folder. A pipe would block the search, and
// opening it can stop the program that writes to it. pdfgrep follows no link inside the folder.
func (r Request) special(folder string) string {
	// pdfgrep cannot read a folder that does not open here either.
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		// filepath.Join would drop a link before "..", and look in another folder than pdfgrep.
		path := strings.TrimSuffix(folder, "/") + "/" + entry.Name()
		// The type of a directory entry is wrong for a file that is mounted on another one.
		info, err := entry.Info()
		if err != nil {
			continue
		}
		switch kind := info.Mode().Type(); {
		case kind.IsDir():
			if found := r.special(path); found != "" {
				return found
			}
		case kind.IsRegular(), kind == fs.ModeSymlink:
		case !r.skips(entry.Name()):
			return path
		}
	}
	return ""
}

// skips reports a name that pdfgrep surely leaves out. It reads no pattern, because pdfgrep reads some in its own way.
// So only the exact name in --exclude is sure, and any pattern in --include can take the file.
func (r Request) skips(name string) bool {
	exact := func(glob string) bool { return utf8.ValidString(glob) && !strings.ContainsAny(glob, `*?[\`) }
	if exact(name) && slices.Contains(r.Exclude, name) {
		return true
	}
	if len(r.Include) == 0 {
		// Without --include, pdfgrep takes "*.pdf" in any case. That leaves out a name with a dot at the start.
		return strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".pdf")
	}
	return !slices.ContainsFunc(r.Include, func(glob string) bool { return glob == name || !exact(glob) })
}
