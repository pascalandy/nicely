package client

import (
	"archive/tar"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// source is one path that the caller adds. root is the name that tar stores for it.
type source struct{ path, root string }

// storedName removes what tar removes from a name: everything through the last "..", then each leading slash.
func storedName(path string) string {
	parts := strings.Split(path, "/")
	start := 0
	for i, part := range parts {
		if part == ".." {
			start = i + 1
		}
	}
	name := strings.TrimLeft(strings.Join(parts[start:], "/"), "/")
	if name == "" {
		return "."
	}
	return name
}

// readSources checks each path before tar runs, and counts what tar must store.
// Exclusions can hide a special file, so the check of the result finds one then.
func readSources(ctx context.Context, paths []string, output string, excludes bool) ([]source, int, error) {
	sources, count := []source{}, 0
	for _, path := range paths {
		if path == "" || strings.ContainsRune(path, 0) {
			return nil, 0, refuse(BadInput, path)
		}
		if trimmed := strings.TrimRight(path, "/"); trimmed != "" {
			path = trimmed
		}
		if err := platform.CheckDistinctPaths(path, output); err != nil {
			return nil, 0, refuse(SamePath, output)
		}
		if err := checkOutside(path, output); err != nil {
			return nil, 0, err
		}
		err := walk(path, func(name string, entry fs.DirEntry, err error) error {
			if stop := stopped(ctx); stop != nil {
				return stop
			}
			if err != nil {
				if excludes && name != path {
					return nil
				}
				return fileError(err, name, "")
			}
			kind := entry.Type()
			if !excludes && !kind.IsRegular() && !kind.IsDir() && kind != fs.ModeSymlink {
				return refuse(UnsupportedFile, name)
			}
			count++
			return nil
		})
		if err != nil {
			return nil, 0, err
		}
		sources = append(sources, source{path, storedName(path)})
	}
	return sources, count, nil
}

// walk visits a path and what it holds. filepath.WalkDir would clean link/../folder, which names another folder.
func walk(path string, visit fs.WalkDirFunc) error {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() {
		var entry fs.DirEntry
		if err == nil {
			entry = fs.FileInfoToDirEntry(info)
		}
		return visit(path, entry, err)
	}
	return fs.WalkDir(os.DirFS(platform.FileArg(path)), ".", func(name string, entry fs.DirEntry, err error) error {
		if name == "." {
			return visit(path, entry, err)
		}
		return visit(path+"/"+name, entry, err)
	})
}

// checkOutside refuses an output below an added folder, because the archive would then hold its own copy.
func checkOutside(path, output string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fileError(err, path, BadInput)
	}
	if !info.IsDir() {
		return nil
	}
	folder, _ := filepath.Split(output)
	if folder == "" {
		folder = "."
	}
	inner, err := realPath(folder)
	if err != nil {
		return fileError(err, folder, BadOutput)
	}
	outer, err := realPath(path)
	if err != nil {
		return fileError(err, path, BadInput)
	}
	if below, err := filepath.Rel(outer, inner); err == nil && below != ".." && !strings.HasPrefix(below, "../") {
		return refuse(OutputInside, output)
	}
	return nil
}

func realPath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

// checkAdded compares each added member with its source.
func checkAdded(ctx context.Context, added []member, sources []source) error {
	for _, m := range added {
		switch {
		case m.kind == tar.TypeDir || m.kind == tar.TypeSymlink || m.kind == tar.TypeLink:
			if len(candidates(m, sources)) == 0 {
				return broken("a member has no source")
			}
		case m.isFile():
			if err := checkContent(ctx, m, sources); err != nil {
				return err
			}
		default:
			return refuse(UnsupportedFile, m.name)
		}
	}
	return nil
}

func candidates(m member, sources []source) []string {
	var paths []string
	for _, s := range sources {
		if s.root == "." {
			// tar stores what .. and / hold without the ./ that it keeps for the folder itself.
			if rest := strings.TrimPrefix(m.key(), "./"); rest != "." {
				paths = append(paths, s.path+"/"+rest)
			} else {
				paths = append(paths, s.path)
			}
			continue
		}
		if rest, found := strings.CutPrefix(m.key(), s.root); found && (rest == "" || rest[0] == '/') {
			paths = append(paths, s.path+rest)
		}
	}
	return paths
}

// checkContent accepts any source that shares the stored name, because tar stores a.txt and ../a.txt under one name.
func checkContent(ctx context.Context, m member, sources []source) error {
	paths := candidates(m, sources)
	if len(paths) == 0 {
		return broken("a member has no source")
	}
	for _, path := range paths {
		sum, err := hashFile(ctx, path)
		if stop := stopped(ctx); stop != nil {
			return stop
		}
		if err == nil && sum == m.sum {
			return nil
		}
	}
	return refuse(InputChanged, paths[0])
}
