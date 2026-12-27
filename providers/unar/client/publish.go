package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

type item struct {
	source, name string
	before       fs.FileInfo
}

// Inspect every staged entry before creating the destination. Only ordinary
// files may leave staging. No existing directory component may be a link.
func publish(ctx context.Context, c provider.Call, stage string, before *platform.OutputListing) (Result, *contract.Outcome) {
	folder := c.Args[1]
	if info, err := os.Lstat(folder); err == nil && !info.IsDir() || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, refusal(c, Occupied)
	}
	var files []item
	var containers []string
	used := map[string]bool{}
	seen := 0
	err := filepath.WalkDir(stage, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == stage {
			return err
		}
		name := strings.TrimPrefix(path, stage+"/")
		if d.IsDir() {
			if c.Flags["copy-time"] == "true" && c.Flags["directory"] == "true" && !strings.Contains(name, "/") {
				if _, e := os.Lstat(folder + "/" + name); errors.Is(e, fs.ErrNotExist) {
					containers = append(containers, name)
				}
			}
			if info, e := os.Lstat(folder + "/" + name); e == nil && !info.IsDir() {
				return fs.ErrExist
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		seen++
		target := name
		for n := 1; ; n++ {
			full := folder + "/" + target
			info, e := os.Lstat(full)
			if errors.Is(e, fs.ErrNotExist) && !used[target] {
				files = append(files, item{path, target, nil})
				used[target] = true
				return nil
			}
			if e != nil && !errors.Is(e, fs.ErrNotExist) {
				return e
			}
			if c.Flags["rename"] == "true" {
				ext := filepath.Ext(name)
				target = strings.TrimSuffix(name, ext) + "-" + strconv.Itoa(n) + ext
				continue
			}
			if info == nil || !info.Mode().IsRegular() {
				return fs.ErrExist
			}
			if c.Flags["overwrite"] != "true" {
				return nil
			}
			if platform.CheckDistinctPaths(c.Args[0], full) != nil || platform.CheckDistinctPaths(c.Flags["password-file"], full) != nil {
				return fs.ErrExist
			}
			if old := before.Find(target); before != nil && (old == nil || !platform.Unchanged(old, info)) {
				return fs.ErrExist
			}
			files = append(files, item{path, target, info})
			return nil
		}
	})
	if errors.Is(err, fs.ErrInvalid) {
		return Result{}, refusal(c, Invalid)
	}
	if err != nil {
		return Result{}, refusal(c, Occupied)
	}
	if seen == 0 {
		return Result{}, refusal(c, Invalid)
	}
	result := Result{Files: len(files)}
	if c.Flags["dry-run"] == "true" || len(files) == 0 {
		return result, nil
	}
	if c.Flags["force"] != "true" {
		for _, file := range files {
			if file.before != nil {
				if ok, out := provider.ConfirmOverwrite(ctx, c, folder+"/"+file.name); !ok {
					return Result{}, &out
				}
			}
		}
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return Result{}, refusal(c, Occupied)
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return Result{}, refusal(c, Occupied)
	}
	defer func() { _ = root.Close() }()
	for i, file := range files {
		if ctx.Err() != nil || file.write(root) != nil {
			return Result{}, refusal(c, contract.Runtime)
		}
		if platform.HasLinks(file.before) {
			for j := i + 1; j < len(files); j++ {
				next := &files[j]
				next.before = platform.AfterReplace(folder+"/"+next.name, next.before, file.before)
			}
		}
	}
	for _, dir := range containers {
		info, err := os.Stat(c.Args[0])
		if err != nil || root.Chtimes(dir, info.ModTime(), info.ModTime()) != nil {
			return Result{}, refusal(c, contract.Runtime)
		}
	}
	return result, nil
}

func (f item) write(root *os.Root) error {
	if err := root.MkdirAll(filepath.Dir(f.name), 0o700); err != nil {
		return err
	}
	src, err := os.Open(f.source)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	name := filepath.Join(filepath.Dir(f.name), ".unar-"+rand.Text())
	tmp, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(name) }()
	_, err = io.Copy(tmp, src)
	closeErr := tmp.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if f.before == nil {
		return root.Link(name, f.name)
	}
	current, err := root.Lstat(f.name)
	if err != nil || !platform.Unchanged(current, f.before) {
		return fs.ErrExist
	}
	// stagedreplace: Compare the pre-probe snapshot during planning, then recheck the rooted file immediately before the move.
	return root.Rename(name, f.name)
}
