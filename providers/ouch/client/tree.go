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

// each visits what a folder holds, parents before their content. fs.WalkDir refuses a folder name that is no UTF-8,
// and filepath.WalkDir drops a link before ".." in the root.
func each(root, folder string, visit func(name string, info fs.FileInfo) error) error {
	entries, err := os.ReadDir(root + "/" + folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if folder != "" {
			name = folder + "/" + name
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if err := visit(name, info); err != nil {
			return err
		}
		if info.IsDir() {
			if err := each(root, name, visit); err != nil {
				return err
			}
		}
	}
	return nil
}

// scan reads the extracted tree. It opens each folder to its owner, and keeps the mode to restore.
func scan(root string) (tree, error) {
	var t tree
	err := each(root, "", func(name string, info fs.FileInfo) (err error) {
		p := root + "/" + name
		m := member{name: name, path: p, kind: KindFile, size: info.Size(), mode: info.Mode().Perm()}
		switch {
		case info.IsDir():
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
	_ = each(dir, "", func(name string, info fs.FileInfo) error {
		if info.IsDir() {
			_ = os.Chmod(dir+"/"+name, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// shown gives a name in one form for the disk and for a listing. ouch hides a part of the format characters and the marks,
// by no rule of Unicode. This form hides them all, and one mark replaces each run.
func shown(name string) string {
	var b strings.Builder
	hidden := false
	for _, r := range path.Clean("/" + name)[1:] {
		if !unicode.IsGraphic(r) || r == unicode.ReplacementChar || unicode.In(r, unicode.Mn, unicode.Me) {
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
