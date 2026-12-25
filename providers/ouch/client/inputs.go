package client

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// sources is what the inputs hold, by the name that each member gets in the archive.
type sources struct {
	members map[string]member
	// skipped counts what --skip-hidden leaves out.
	skipped int
	folders []fs.FileInfo
	r       CompressRequest
	f       format
}

func unsupported(text, path string) error { return fail(CodeUnsupportedInput, text, path) }

// baseName gives the name of an input in the archive, also for "." or a path that ends in "..".
func baseName(path string) (string, error) {
	last := path[strings.LastIndexByte(path, '/')+1:]
	if last == "" || last == "." || last == ".." {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		if path, err = filepath.Abs(real); err != nil {
			return "", err
		}
	}
	return filepath.Base(path), nil
}

// readInputs walks each input before the run, because ouch blocks on a pipe and loses a repeated name.
func (r CompressRequest) readInputs(f format) (*sources, error) {
	s := &sources{members: map[string]member{}, r: r, f: f}
	if f.archive == "" && len(r.Inputs) > 1 {
		return s, invalid("bundle", "the format %s holds one file", f)
	}
	for _, input := range r.Inputs {
		if _, err := os.Stat(input); errors.Is(err, fs.ErrNotExist) {
			if _, lstat := os.Lstat(input); lstat != nil {
				return s, fail(CodeFileNotFound, "file_not_found", input)
			}
		}
		name, err := baseName(input)
		if err != nil {
			return s, invalid("input", "%s", err)
		}
		if name == "/" {
			return s, invalid("input", "the root folder is no input")
		}
		if _, taken := s.members[name]; taken {
			return s, unsupported("same_name", input)
		}
		if err := s.walk(name, input, nil, false); err != nil {
			return s, err
		}
	}
	return s, nil
}

// kindOf reads one path as the format stores it: as a link, or as what the link names.
func (s *sources) kindOf(path string, top bool) (fs.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Type() != fs.ModeSymlink {
		return info, err
	}
	keepsLink := s.f.archive == "tar" || s.f.archive == "zip"
	if keepsLink && !s.r.FollowSymlinks {
		if behind, err := os.Stat(path); top && err == nil && behind.IsDir() {
			return info, unsupported("folder_link", path)
		}
		return info, nil
	}
	behind, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return info, unsupported("broken_link", path)
	}
	if err == nil && behind.IsDir() && s.f.archive == "7z" && !s.r.FollowSymlinks {
		return info, unsupported("folder_link", path)
	}
	return behind, err
}

func (s *sources) walk(name, path string, above []fs.FileInfo, hidden bool) error {
	if hidden {
		// ouch never opens a hidden member here, so only its count matters.
		s.skipped++
		entries, _ := os.ReadDir(path)
		for _, e := range entries {
			_ = s.walk(name+"/"+e.Name(), path+"/"+e.Name(), nil, true)
		}
		return nil
	}
	info, err := s.kindOf(path, above == nil)
	if errors.Is(err, fs.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	if err != nil {
		return err
	}
	if s.f.archive != "" && s.f.archive != "tar" && !utf8.ValidString(name) {
		return unsupported("name_not_utf8", path)
	}
	if s.f.archive == "zip" && strings.Contains(name, `\`) {
		return unsupported("name_backslash", path)
	}
	m := member{name: name, path: path, kind: KindFile, size: info.Size()}
	switch {
	case info.Mode().Type() == fs.ModeSymlink:
		m.kind = KindLink
		if m.target, err = os.Readlink(path); err != nil {
			return err
		}
		if !strings.HasPrefix(m.target, "/") && !filepath.IsLocal(filepath.Join(filepath.Dir(name), m.target)) {
			return unsupported("link_leaves", path)
		}
	case info.IsDir():
		if s.f.archive == "" {
			return invalid("bundle", "the format %s holds one file and no folder", s.f)
		}
		m.kind = KindFolder
	case !info.Mode().IsRegular():
		return unsupported("special_file", path)
	default:
		if err := checkInput(path); err != nil {
			return err
		}
		if s.f.archive == "" && s.f.streams[0] == "sz" && info.Size() == 0 {
			return unsupported("empty_sz", path)
		}
	}
	s.members[name] = m
	if m.kind != KindFolder {
		return nil
	}
	if slices.ContainsFunc(above, func(i fs.FileInfo) bool { return os.SameFile(i, info) }) {
		return unsupported("link_loop", path)
	}
	s.folders = append(s.folders, info)
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		hidden := s.r.SkipHidden && strings.HasPrefix(e.Name(), ".")
		if err := s.walk(name+"/"+e.Name(), strings.TrimSuffix(path, "/")+"/"+e.Name(), append(slices.Clone(above), info), hidden); err != nil {
			return err
		}
	}
	return nil
}

// holds reports whether a folder is one of the walked folders, or lies in one.
func (s *sources) holds(dir string) (bool, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false, err
	}
	if real, err = filepath.Abs(real); err != nil {
		return false, err
	}
	for {
		info, err := os.Stat(real)
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(s.folders, func(i fs.FileInfo) bool { return os.SameFile(i, info) }) {
			return true, nil
		}
		if real == filepath.Dir(real) {
			return false, nil
		}
		real = filepath.Dir(real)
	}
}
