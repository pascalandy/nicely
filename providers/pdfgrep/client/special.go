package client

import (
	"io/fs"
	"os"
	"path/filepath"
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

// skips reports a name that pdfgrep surely leaves out. A glob with a bracket or a backslash is never sure.
func (r Request) skips(name string) bool {
	if !utf8.ValidString(name) {
		return false
	}
	for _, glob := range r.Exclude {
		if fits, sure := match(glob, name); fits && sure {
			return true
		}
	}
	if len(r.Include) == 0 {
		return strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), ".pdf")
	}
	for _, glob := range r.Include {
		if fits, sure := match(glob, name); fits || !sure {
			return false
		}
	}
	return true
}

// match reads "*" and "?" as pdfgrep does. Only a dot in the glob takes a dot at the start of a name.
func match(glob, name string) (fits, sure bool) {
	if strings.ContainsAny(glob, `[\`) || !utf8.ValidString(glob) {
		return false, false
	}
	if strings.HasPrefix(name, ".") && !strings.HasPrefix(glob, ".") {
		return false, true
	}
	fits, err := filepath.Match(glob, name)
	return fits, err == nil
}
