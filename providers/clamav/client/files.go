package client

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// kernelFolders hold no stored files. clamscan leaves out /proc too.
var kernelFolders = []string{"/proc", "/sys", "/dev"}

// expand checks each path, and replaces a folder with its files. It counts the links, the special
// files, and the subfolders that it leaves out. clamscan itself drops deep folders without a word.
func expand(ctx context.Context, paths []string, recursive bool) ([]File, int, error) {
	w := walker{ctx: ctx, recursive: recursive}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, 0, inputError("input", path, err)
		}
		if info.IsDir() {
			if _, err := os.ReadDir(path); err != nil {
				return nil, 0, inputError("input", path, err)
			}
			w.folder(path)
			continue
		}
		if err := checkFile("input", path); err != nil {
			return nil, 0, err
		}
		w.files = append(w.files, File{Path: path})
	}
	return w.files, w.skipped, nil
}

type walker struct {
	ctx       context.Context
	recursive bool
	files     []File
	skipped   int
}

func (w *walker) folder(path string) {
	if w.ctx.Err() != nil {
		return
	}
	if abs, err := filepath.Abs(path); err == nil && slices.Contains(kernelFolders, abs) {
		w.skipped++
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		w.files = append(w.files, File{Path: path, Err: inputError("input", path, err)})
		return
	}
	for _, entry := range entries {
		// Join would clean a ".." that follows a symlink.
		child := strings.TrimSuffix(path, "/") + "/" + entry.Name()
		switch {
		case entry.Type().IsRegular():
			w.files = append(w.files, File{Path: child})
		case entry.IsDir() && w.recursive:
			w.folder(child)
		default:
			w.skipped++
		}
	}
}
