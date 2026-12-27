package client

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Compare identities too, since the filesystem may fold case or link names.
func protectsInput(from, path string) bool {
	if !safe(from) {
		return true
	}
	if _, err := folder(filepath.Dir(from)); err != nil {
		return true
	}
	source, err := os.Lstat(from)
	if err != nil {
		return true
	}
	for p := path; p != "."; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if err != nil || os.SameFile(source, info) {
			return true
		}
	}
	return false
}

func (r request) targetName(op, name string) (string, bool) {
	ext := ""
	if op == "f2 pair" {
		ext = filepath.Ext(name)
		name = strings.TrimSuffix(name, ext)
	}
	if !r.pattern.MatchString(name) {
		return "", false
	}
	return r.pattern.ReplaceAllString(name, r.replacement) + ext, true
}

// Validate generated names before f2 can classify them as conflicts or number them.
func (r request) validateNames(op string) error {
	entries, err := os.ReadDir(r.source)
	if err != nil {
		return errInvalid
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || entry.IsDir() != (op == "f2 directories") {
			continue
		}
		if name, matched := r.targetName(op, entry.Name()); matched && (!safe(name) || name == ".") {
			return errInvalid
		}
	}
	return nil
}

// Restrict f2's conflict check to empty directories, even for metacharacter names.
func (r *request) emptyPattern() (string, error) {
	entries, err := os.ReadDir(r.source)
	if err != nil {
		return "", errInvalid
	}
	r.empty = map[string]os.FileInfo{}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		path := filepath.Join(r.source, entry.Name())
		info, err := folder(path)
		if err != nil {
			return "", errInvalid
		}
		children, err := os.ReadDir(path)
		if err != nil {
			return "", errInvalid
		}
		if len(children) == 0 {
			r.empty[path] = info
			names = append(names, regexp.QuoteMeta(entry.Name()))
		}
	}
	return "^(" + strings.Join(names, "|") + ")$", nil
}
