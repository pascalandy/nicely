package client

import (
	"io/fs"
	"os"
	"path"
	"strconv"
	"strings"
	"unicode"
)

func itoa(n int) string { return strconv.Itoa(n) }

// The kinds of a member.
const (
	KindFile     = "file"
	KindFolder   = "folder"
	KindLink     = "link"
	KindHardlink = "hardlink"
)

// member is one file, folder, or link on disk. Its name is relative to the root of its tree.
type member struct {
	name, path, kind, target string
	size                     int64
	mode                     fs.FileMode
}

// tree is what an archive holds, parents before their content.
type tree struct {
	members []member
	Totals
}

// Totals counts the members of an archive.
type Totals struct {
	Files, Folders, Links int
	Bytes                 int64
}

func (t *tree) add(m member) {
	t.members = append(t.members, m)
	switch m.kind {
	case KindFolder:
		t.Folders++
	case KindLink:
		t.Links++
	default:
		t.Files++
		t.Bytes += m.size
	}
}

// scan reads the extracted tree. It opens each folder to its owner, and keeps the mode to restore.
func scan(root string) (tree, error) {
	var t tree
	// A walk of the relative names keeps the meaning of a link before ".." in the root.
	err := fs.WalkDir(os.DirFS(root), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		p := root + "/" + name
		info, err := d.Info()
		if err != nil {
			return err
		}
		m := member{name: name, path: p, kind: KindFile, size: info.Size(), mode: info.Mode().Perm()}
		switch {
		case d.IsDir():
			m.kind = KindFolder
			if m.mode&0o700 != 0o700 {
				if err := os.Chmod(p, m.mode|0o700); err != nil {
					return err
				}
			}
		case info.Mode().Type() == fs.ModeSymlink:
			m.kind = KindLink
			if m.target, err = os.Readlink(p); err != nil {
				return err
			}
		case !info.Mode().IsRegular():
			return fs.ErrInvalid
		}
		t.add(m)
		return nil
	})
	return t, err
}

// removeTree removes a private folder, even when an archive made one of its folders read-only.
func removeTree(dir string) {
	_ = fs.WalkDir(os.DirFS(dir), ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(dir+"/"+name, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// shown gives a name as a listing of ouch shows it, where one mark replaces each run of bytes that it hides.
func shown(name string) string {
	var b strings.Builder
	hidden := false
	for _, r := range path.Clean("/" + name)[1:] {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			if !hidden {
				b.WriteRune(unicode.ReplacementChar)
			}
			hidden = true
			continue
		}
		hidden = false
		b.WriteRune(r)
	}
	return b.String()
}

// complete checks that the tree holds each listed member. ouch exits 0 when it skips one.
func (t tree) complete(input string, listed []string) error {
	have := map[string]bool{"": true}
	for _, m := range t.members {
		have[shown(m.name)] = true
	}
	for _, name := range listed {
		if !have[shown(name)] || hasParent(name) {
			e := fail(CodeUnsafeArchive, "unsafe_archive", input)
			e.Detail = name
			return e
		}
	}
	return nil
}

func hasParent(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}
