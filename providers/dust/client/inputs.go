package client

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

// maxListBytes bounds the file that names the paths to measure.
const maxListBytes = 16_000_000

// checkInputs refuses what dust would skip, replace with the current folder,
// or wait for, while it exits 0.
func (q Query) checkInputs() error {
	roots := q.Paths
	if q.ListFile != "" {
		listed, err := readList(q.ListFile, q.NulList)
		if err != nil {
			return err
		}
		roots = append(append([]string{}, roots...), listed...)
	}
	for _, root := range roots {
		if err := checkRoot(root); err != nil {
			return err
		}
	}
	if q.IgnoreFile == "" {
		return nil
	}
	return checkFile(q.IgnoreFile)
}

func checkRoot(root string) error {
	if root == "" || !utf8.ValidString(root) {
		return Usage("bad_path", root)
	}
	info, err := os.Stat(root)
	if err == nil && !info.IsDir() && !info.Mode().IsRegular() {
		return Usage("not_measurable", root)
	}
	if err == nil && info.IsDir() {
		var dir *os.File
		if dir, err = os.Open(root); err == nil {
			return dir.Close()
		}
	}
	return pathError(err, root, "not_measurable")
}

func checkFile(path string) error {
	return pathError(platform.CheckRegularInput(path), path, "not_a_file")
}

func pathError(err error, path, otherwise string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	}
	return Usage(otherwise, path)
}

// readList returns the paths of a list, as dust splits them.
func readList(path string, nul bool) ([]string, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, pathError(err, path, "not_a_file")
	}
	if info.Size() > maxListBytes {
		return nil, Usage("list_too_large", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, pathError(err, path, "not_a_file")
	}
	if !utf8.Valid(data) {
		return nil, Usage("list_not_utf8", path)
	}
	separator := "\n"
	if nul {
		separator = "\x00"
	}
	var paths []string
	for entry := range strings.SplitSeq(string(data), separator) {
		if !nul {
			entry = strings.TrimSuffix(entry, "\r")
		}
		if entry != "" {
			paths = append(paths, entry)
		}
	}
	if len(paths) == 0 {
		return nil, Usage("empty_list", path)
	}
	return paths, nil
}
