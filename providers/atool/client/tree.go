package client

import (
	"bytes"
	"crypto/sha256"
	"io"
	"io/fs"
	"os"
	"path"
)

// The kinds of a member. A special member is a device, a pipe, or a socket.
const (
	KindFile     = "file"
	KindFolder   = "folder"
	KindLink     = "link"
	KindHardlink = "hardlink"
	KindSpecial  = "special"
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

func (t *Totals) count(kind string, size int64) {
	switch kind {
	case KindSpecial:
	case KindFolder:
		t.Folders++
	case KindLink:
		t.Links++
	default:
		t.Files++
		t.Bytes += size
	}
}

// Join adds the counts of another archive.
func (t *Totals) Join(o Totals) {
	t.Files, t.Folders, t.Links, t.Bytes = t.Files+o.Files, t.Folders+o.Folders, t.Links+o.Links, t.Bytes+o.Bytes
}

func (t *tree) add(m member) {
	t.members = append(t.members, m)
	t.count(m.kind, m.size)
}

// top gives the members at the root of the tree.
func (t tree) top() []member {
	var found []member
	for _, m := range t.members {
		if path.Dir(m.name) == "." {
			found = append(found, m)
		}
	}
	return found
}

// each visits what a folder holds, parents before their content. fs.WalkDir refuses a name that is no UTF-8.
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

// parents adds each folder that a longer name implies. A zip or a 7z may leave them out.
func parents(members []member) map[string]member {
	all := map[string]member{}
	for _, m := range members {
		all[m.name] = m
	}
	for _, m := range members {
		for up := path.Dir(m.name); up != "."; up = path.Dir(up) {
			if _, known := all[up]; !known {
				all[up] = member{name: up, kind: KindFolder}
			}
		}
	}
	return all
}

// sameTree checks that the new archive gives back each source with the same kind, link, and bytes.
func sameTree(output string, sources, copied []member) error {
	want, got := parents(sources), parents(copied)
	if len(want) != len(got) {
		return errShape(output, "the archive holds %d members and not %d", len(got), len(want))
	}
	for name, from := range want {
		to, known := got[name]
		if !known || to.kind != from.kind || to.target != from.target {
			return errShape(output, "the archive lost or changed the member %s", name)
		}
		if from.kind == KindFile {
			if err := sameContent(output, from.path, to.path); err != nil {
				return err
			}
		}
	}
	return nil
}

func sameContent(output, source, copied string) error {
	a, err := digest(source)
	if err != nil {
		return err
	}
	b, err := digest(copied)
	if err == nil && !bytes.Equal(a, b) {
		err = errShape(output, "the archive holds other bytes than its source %s", source)
	}
	return err
}

func digest(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return h.Sum(nil), err
}
