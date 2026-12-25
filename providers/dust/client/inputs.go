package client

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

// maxTextBytes bounds the file of an option.
const maxTextBytes = 16_000_000

// checkInputs refuses what dust would skip, replace with the current folder,
// or wait for, while it exits 0. dust ignores its path arguments when it reads a list.
func (q Query) checkInputs() error {
	if q.ListFile != "" && len(q.Paths) > 0 {
		return Usage("paths_and_list", q.ListFile)
	}
	roots := q.Paths
	if q.ListFile != "" {
		listed, err := readList(q.ListFile, q.NulList)
		if err != nil {
			return err
		}
		roots = listed
	}
	for _, root := range roots {
		if err := checkRoot(root); err != nil {
			return err
		}
	}
	if q.IgnoreFile == "" {
		return nil
	}
	_, err := readText(q.IgnoreFile)
	return err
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

// readText reads an option file, which dust accepts only as UTF-8 text.
func readText(path string) (string, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return "", pathError(err, path, "not_a_file")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", pathError(err, path, "not_a_file")
	}
	if info.Size() > maxTextBytes {
		return "", Usage("file_too_large", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", pathError(err, path, "not_a_file")
	}
	if !utf8.Valid(data) {
		return "", Usage("file_not_utf8", path)
	}
	return string(data), nil
}

// readList returns the paths of a list, as dust splits them.
func readList(path string, nul bool) ([]string, error) {
	text, err := readText(path)
	if err != nil {
		return nil, err
	}
	separator := "\n"
	if nul {
		separator = "\x00"
	}
	var paths []string
	for entry := range strings.SplitSeq(text, separator) {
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
