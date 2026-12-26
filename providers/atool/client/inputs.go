package client

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/platform"
)

// load is what one new archive takes in: the folder that atool runs from, its arguments, and every member.
type load struct {
	base    string
	args    []string
	members []member
}

func unsupported(text, path string) error { return fail(CodeUnsupported, text, path) }

// place finds the folder that gives each input its name in the archive.
// Local paths keep their folders. Other paths must share one parent folder, and keep their last name only.
func place(p plan) (base string, names []string, err error) {
	flat := p.f.shape == "cpio" || p.f.shape == "ar"
	if !flat && !slices.ContainsFunc(p.Inputs, func(in string) bool {
		return !filepath.IsLocal(in) || strings.Contains("/"+in+"/", "/../") || path.Clean(in) == "."
	}) {
		for _, in := range p.Inputs {
			names = append(names, path.Clean(in))
		}
		return ".", names, nil
	}
	for i, in := range p.Inputs {
		dir, name := filepath.Split(strings.TrimRight(in, "/"))
		if name == "" || name == "." || name == ".." {
			return "", nil, invalid("name", "an input needs a name of its own")
		}
		if dir == "" {
			dir = "./"
		}
		if i == 0 {
			base = dir
		}
		a, errA := os.Stat(base)
		b, errB := os.Stat(dir)
		if errA == nil && errB == nil && !os.SameFile(a, b) {
			return "", nil, invalid("parents", "the inputs have different parent folders")
		}
		names = append(names, name)
	}
	return platform.FileArg(base), names, nil
}

// readInputs walks each input before the run, because a helper blocks on a pipe and skips what it cannot read.
func readInputs(p plan) (load, error) {
	var l load
	if p.f.stream() && len(p.Inputs) > 1 {
		return l, invalid("bundle", "the format %s holds one file", p.f.name)
	}
	for _, in := range p.Inputs {
		if _, err := os.Lstat(in); errors.Is(err, fs.ErrNotExist) {
			return l, fail(CodeFileNotFound, "file_not_found", in)
		}
		if !utf8.ValidString(in) {
			return l, invalid("name", "the path of an input must be UTF-8 text")
		}
	}
	var names []string
	var err error
	if l.base, names, err = place(p); err != nil {
		return l, err
	}
	seen := map[string]bool{}
	for i, name := range names {
		if err := l.walk(p.f, name, p.Inputs[i], true, seen); err != nil {
			return l, err
		}
		if strings.HasPrefix(name, "-") || strings.HasPrefix(name, "@") {
			if p.f.shape == "7z" && strings.Contains(name, "/") {
				// 7z drops the folders of a path that starts with ./
				return l, unsupported("folders_lost", p.Inputs[i])
			}
			name = "./" + name
		}
		l.args = append(l.args, name)
	}
	return l, nil
}

func (l *load) walk(f format, name, from string, top bool, seen map[string]bool) error {
	if seen[name] {
		return invalid("archives", "two inputs give the member %s", name)
	}
	seen[name] = true
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	m := member{name: name, path: from, kind: KindFile, size: info.Size()}
	if info.Mode().Type() == fs.ModeSymlink {
		behind, err := os.Stat(from)
		switch {
		case err == nil && behind.IsDir() && (top || !f.links):
			return unsupported("folder_link", from)
		case f.links:
			m.kind, m.size = KindLink, 0
			m.target, err = os.Readlink(from)
			l.members = append(l.members, m)
			return err
		case err != nil:
			return unsupported("broken_link", from)
		}
		info, m.size = behind, behind.Size()
	}
	switch {
	case info.IsDir() && f.stream():
		return invalid("bundle", "the format %s holds one file and no folder", f.name)
	case info.IsDir() && f.shape == "ar":
		return unsupported("folder_in_ar", from)
	case !info.IsDir() && !info.Mode().IsRegular():
		return unsupported("special_file", from)
	case !f.links && !f.stream() && (!utf8.ValidString(name) || strings.ContainsAny(name, "\\\n")):
		return unsupported("odd_name", from)
	case !info.IsDir():
		l.members = append(l.members, m)
		return checkInput(from)
	}
	m.kind = KindFolder
	l.members = append(l.members, m)
	entries, err := os.ReadDir(from)
	if errors.Is(err, fs.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", from)
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := l.walk(f, name+"/"+e.Name(), strings.TrimSuffix(from, "/")+"/"+e.Name(), false, seen); err != nil {
			return err
		}
	}
	return nil
}
