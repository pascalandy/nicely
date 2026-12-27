package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// checkFolder reports whether the folder is new, and refuses each entry that already exists.
func checkFolder(folder string, top []string) (bool, error) {
	if err := guard(folder); err != nil {
		var refused *SubjectError
		if errors.As(err, &refused) && refused.Reason == BadInput {
			return false, refuse(BadFolder, folder)
		}
		return false, err
	}
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(folder); err == nil {
			return false, refuse(BadFolder, folder)
		}
		parent, _ := filepath.Split(strings.TrimRight(folder, "/"))
		if parent == "" {
			parent = "."
		}
		if info, err := os.Stat(parent); err != nil || !info.IsDir() {
			return false, refuse(BadFolder, folder)
		}
		return true, nil
	}
	if err != nil {
		return false, fileError(err, folder, BadFolder)
	}
	if !info.IsDir() {
		return false, refuse(BadFolder, folder)
	}
	for _, name := range top {
		if _, err := os.Lstat(folder + "/" + name); err == nil {
			return false, refuse(OutputExists, folder+"/"+name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, fileError(err, folder+"/"+name, "")
		}
	}
	return false, nil
}

func folderError(err error, path string) error {
	if errors.Is(err, fs.ErrExist) {
		return refuse(OutputConflict, path)
	}
	return fileError(err, path, "")
}

// extractInto fills a private folder first, so a failure leaves nothing behind. check returns the names to place.
func extractInto(ctx context.Context, folder string, creates bool, produce func(stage string) error, check func(tree *os.Root, stage string, allowed fs.FileMode) ([]string, error)) (names []string, err error) {
	if creates {
		if err := os.Mkdir(folder, 0o777); err != nil {
			return nil, folderError(err, folder)
		}
		defer func() {
			if err != nil {
				// Remove fails on a folder that another program uses, and then keeps it.
				_ = os.Remove(folder)
			}
		}()
	}
	root, err := os.OpenRoot(platform.FileArg(folder))
	if err != nil {
		return nil, fileError(err, folder, "")
	}
	defer func() { _ = root.Close() }()
	private := stagePrefix + rand.Text()
	if err := root.Mkdir(private, 0o700); err != nil {
		return nil, fileError(err, folder, "")
	}
	defer discard(root, private)
	// The mode of a new folder shows the umask, which the entries of an image must respect too.
	probe := private + "/probe"
	if err := root.Mkdir(probe, 0o777); err != nil {
		return nil, fileError(err, folder, "")
	}
	info, err := root.Lstat(probe)
	if err != nil {
		return nil, &RuntimeError{err}
	}
	stage := private + "/tree"
	if err := produce(root.Name() + "/" + stage); err != nil {
		return nil, err
	}
	// The folder in the image can be read-only, and its entries leave this copy of it.
	if err := root.Chmod(stage, 0o700); err != nil {
		return nil, &RuntimeError{err}
	}
	if names, err = check(root, stage, info.Mode().Perm()); err != nil {
		return nil, err
	}
	if stop := stopped(ctx); stop != nil {
		return nil, stop
	}
	for _, name := range names {
		if err := settle(root, stage+"/"+name, name); err != nil {
			return nil, folderError(err, folder+"/"+name)
		}
	}
	return names, nil
}

// discard removes the private folder. An image can leave folders in it that refuse a removal.
func discard(root *os.Root, private string) {
	_ = fs.WalkDir(root.FS(), private, func(name string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			_ = root.Chmod(name, 0o700)
		}
		return nil
	})
	_ = root.RemoveAll(private)
}

// checkTree compares the type and the content of each entry with the image. It leaves only the allowed bits of each mode.
func checkTree(ctx context.Context, root *os.Root, stage string, final map[string]Node, allowed fs.FileMode) error {
	// An image can store a folder or a file that its owner cannot read. Open each one for the check, parents first.
	for _, name := range slices.Sorted(maps.Keys(final)) {
		place := stage + "/" + name
		info, err := root.Lstat(place)
		if err != nil || info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		mode := info.Mode().Perm() & allowed
		if err := root.Chmod(place, mode|0o700); err != nil {
			return &RuntimeError{err}
		}
		// The deferred calls run in reverse order, so children come first. No set-user-ID bit comes back.
		defer func() { _ = root.Chmod(place, mode) }()
	}
	for name, want := range final {
		place := stage + "/" + name
		info, err := root.Lstat(place)
		if err != nil {
			return &RuntimeError{err}
		}
		ok := false
		switch want.Type {
		case typeFile, typeCatalog:
			ok = info.Mode().IsRegular() && info.Size() == want.Size
			if ok && want.Type == typeFile && !want.packed {
				f, err := root.Open(place)
				if err != nil {
					return &RuntimeError{err}
				}
				sum, _, err := hash(contextReader{ctx, f})
				_ = f.Close()
				if err != nil {
					return err
				}
				ok = sum == want.sum
			}
		case typeFolder:
			ok = info.IsDir()
		case typeLink:
			target, err := root.Readlink(place)
			ok = err == nil && target == want.Target
		}
		if !ok {
			return broken("an extracted entry differs: " + path.Clean(name))
		}
	}
	return nil
}

// settle moves one checked entry into the folder. A link and a rename to a filled folder both refuse to replace.
func settle(root *os.Root, from, to string) error {
	info, err := root.Lstat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return root.Link(from, to)
	}
	if _, err := root.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return &fs.PathError{Op: "place", Path: to, Err: fs.ErrExist}
	}
	// A rename changes the ".." entry of the folder, so the folder itself must be writable.
	mode := info.Mode().Perm()
	if mode&0o200 == 0 {
		if err := root.Chmod(from, mode|0o200); err != nil {
			return err
		}
	}
	// stagedreplace: Only a new directory is installed here. At the move, Go refuses an existing file or populated directory.
	if err := root.Rename(from, to); err != nil {
		return err
	}
	if mode&0o200 == 0 {
		return root.Chmod(to, mode)
	}
	return nil
}
