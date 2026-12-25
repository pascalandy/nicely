package client

import (
	"context"
	"crypto/sha256"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// localNode is one local file that goes into an image, or that an image is compared with.
type localNode struct {
	kind   byte
	size   int64
	target string
	sum    [sha256.Size]byte
}

// readLocal reads a file or a folder. Each key is the path below it, and the path itself has the empty key.
func readLocal(ctx context.Context, name string, exclude []string) (map[string]localNode, error) {
	if err := guard(name); err != nil {
		return nil, err
	}
	nodes := map[string]localNode{}
	err := walk(name, func(below string, entry fs.DirEntry, err error) error {
		if stop := stopped(ctx); stop != nil {
			return stop
		}
		full := name
		if below != "" {
			full = name + "/" + below
		}
		if err != nil {
			return fileError(err, full, "")
		}
		if below != "" && excluded(path.Base(below), exclude) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		node, err := readNode(ctx, full, entry)
		nodes[below] = node
		return err
	})
	if err != nil {
		return nil, err
	}
	return nodes, nil
}

func readNode(ctx context.Context, name string, entry fs.DirEntry) (node localNode, err error) {
	switch entry.Type() {
	case fs.ModeDir:
		return localNode{kind: typeFolder}, nil
	case fs.ModeSymlink:
		target, err := os.Readlink(name)
		if err != nil {
			return node, fileError(err, name, "")
		}
		return localNode{kind: typeLink, target: target}, nil
	case 0:
		f, err := os.Open(name)
		if err != nil {
			return node, fileError(err, name, "")
		}
		defer func() { _ = f.Close() }()
		node.kind = typeFile
		node.sum, node.size, err = hash(contextReader{ctx, f})
		if err != nil {
			return node, fileError(err, name, "")
		}
		return node, nil
	}
	return node, refuse(UnsupportedFile, name)
}

func excluded(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if match, err := path.Match(pattern, name); err == nil && match {
			return true
		}
	}
	return false
}

// walk visits a path and what it holds. filepath.WalkDir would clean link/../folder, which names another folder.
func walk(name string, visit fs.WalkDirFunc) error {
	info, err := os.Lstat(name)
	if err != nil {
		return visit("", nil, err)
	}
	if !info.IsDir() {
		return visit("", fs.FileInfoToDirEntry(info), nil)
	}
	return fs.WalkDir(os.DirFS(platform.FileArg(name)), ".", func(below string, entry fs.DirEntry, err error) error {
		if below == "." {
			below = ""
		}
		return visit(below, entry, err)
	})
}

// checkOutside refuses an output below an added folder, because the image would then hold its own copy.
func checkOutside(source, output string) error {
	if platform.CheckDistinctPaths(source, output) != nil {
		return refuse(SamePath, output)
	}
	info, err := os.Lstat(source)
	if err != nil {
		return fileError(err, source, BadInput)
	}
	if !info.IsDir() {
		return nil
	}
	folder, _ := filepath.Split(output)
	inner, err := filepath.Abs(resolve(folder + "."))
	if err != nil {
		return fileError(err, output, BadOutput)
	}
	outer, err := filepath.Abs(resolve(source))
	if err != nil {
		return fileError(err, source, BadInput)
	}
	if below, err := filepath.Rel(outer, inner); err == nil && below != ".." && !strings.HasPrefix(below, "../") {
		return refuse(OutputInside, output)
	}
	return nil
}

// join gives the path in the image of a local path below a source.
func join(target, below string) string { return path.Join(target, below) }

// matches tells whether an entry holds what a local file holds.
func (n localNode) matches(entry Node) bool {
	if n.kind != entry.Type {
		return false
	}
	switch n.kind {
	case typeFile:
		return entry.packed || n.size == entry.Size && n.sum == entry.sum
	case typeLink:
		return n.target == entry.Target
	}
	return true
}

// checkStored compares each local file with its entry in a new image.
func checkStored(local map[string]localNode, target string, im *Image) error {
	for below, node := range local {
		name := join(target, below)
		entry, found := im.Nodes[name]
		if !found {
			return broken("an entry is missing")
		}
		if !im.bootFile(name) && !node.matches(entry) {
			return refuse(InputChanged, name)
		}
	}
	return nil
}

// bootFile tells whether xorriso may patch the content of an entry with its own address.
func (im *Image) bootFile(name string) bool {
	for _, boot := range im.Boot {
		if boot.Path == name {
			return true
		}
	}
	return false
}
