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
	"github.com/pascalandy/nicely/sdk/provider"
)

// Extracted reports what an extraction wrote or plans to write.
type Extracted struct {
	Folder string
	// Creates is true when the folder did not exist.
	Creates bool
	Entries int
	Bytes   int64
}

// localName cleans the name of a member. It refuses an absolute name and any "..".
func localName(name string) (string, bool) {
	if name == "" || name[0] == '/' || slices.Contains(strings.Split(name, "/"), "..") {
		return "", false
	}
	return path.Clean(name), true
}

// layout is what an archive must leave in the folder. The last copy of a name wins.
type layout struct {
	final map[string]Entry
	top   []string
}

// arrange refuses each member that could write or point outside the folder.
//
// A symbolic link may start with "..", but no ".." may follow another element, because that element can be a link.
// No member may sit below a link, so the folder of each link is a real folder and its depth is known.
func arrange(archive string, entries []Entry) (layout, error) {
	links := map[string]bool{}
	for _, entry := range entries {
		if entry.Kind == KindSymlink {
			links[path.Clean(entry.Name)] = true
		}
	}
	plan := layout{final: map[string]Entry{}}
	for _, entry := range entries {
		if entry.Kind == KindLabel {
			continue
		}
		name, ok := localName(entry.Name)
		if !ok || entry.Kind == KindOther || belowLink(name, links) {
			return plan, refuse(UnsafeMember, entry.Name)
		}
		switch entry.Kind {
		case KindSymlink:
			if !staysInside(name, entry.Target) {
				return plan, refuse(UnsafeMember, entry.Name)
			}
		case KindHardLink:
			target, ok := localName(entry.Target)
			if !ok || links[target] || belowLink(target, links) {
				return plan, refuse(UnsafeMember, entry.Name)
			}
			first, found := plan.final[target]
			if !found || first.Kind == KindFolder {
				return plan, refuse(InvalidArchive, archive)
			}
			// The link shares the content of its target.
			entry.Size = first.Size
		}
		if name == "." {
			continue
		}
		plan.final[name] = entry
		if first, _, _ := strings.Cut(name, "/"); !slices.Contains(plan.top, first) {
			plan.top = append(plan.top, first)
		}
	}
	return plan, nil
}

func belowLink(name string, links map[string]bool) bool {
	for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
		if links[folder] {
			return true
		}
	}
	return false
}

func staysInside(name, target string) bool {
	if target == "" || target[0] == '/' {
		return false
	}
	depth, down := strings.Count(name, "/"), false
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if depth--; down || depth < 0 {
				return false
			}
		default:
			down = true
		}
	}
	return true
}

// Extract writes the members of an archive below a folder. It never replaces an entry of the folder.
func (c Client) Extract(ctx context.Context, call provider.Call, archive, folder string, dryRun bool) (Extracted, error) {
	if err := c.ready(ctx, call); err != nil {
		return Extracted{}, err
	}
	entries, err := c.list(ctx, call, archive)
	if err != nil {
		return Extracted{}, err
	}
	plan, err := arrange(archive, entries)
	if err != nil {
		return Extracted{}, err
	}
	creates, err := checkFolder(folder, plan.top)
	if err != nil {
		return Extracted{}, err
	}
	result := Extracted{Folder: folder, Creates: creates, Entries: len(plan.final)}
	for _, entry := range plan.final {
		if entry.Kind == KindFile {
			result.Bytes += entry.Size
		}
	}
	if dryRun {
		return result, nil
	}
	if creates {
		if err := os.Mkdir(folder, 0o777); err != nil {
			return Extracted{}, folderError(err, folder)
		}
	}
	if err := c.extractInto(ctx, call, archive, folder, plan); err != nil {
		if creates {
			// Remove fails on a folder that another program uses, and then keeps it.
			_ = os.Remove(folder)
		}
		return Extracted{}, err
	}
	return result, nil
}

// checkFolder reports whether the folder is new, and refuses each entry that already exists.
func checkFolder(folder string, top []string) (bool, error) {
	info, err := os.Stat(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(folder); err == nil {
			return false, refuse(BadFolder, folder)
		}
		parent, _ := filepath.Split(strings.TrimRight(folder, "/"))
		if parent == "" {
			parent = "."
		}
		if info, err := os.Stat(parent); folder == "" || err != nil || !info.IsDir() {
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

// extractInto extracts into a private folder first, so a failure leaves nothing behind.
func (c Client) extractInto(ctx context.Context, call provider.Call, archive, folder string, plan layout) error {
	root, err := os.OpenRoot(platform.FileArg(folder))
	if err != nil {
		return fileError(err, folder, "")
	}
	defer func() { _ = root.Close() }()
	private := stagePrefix + rand.Text()
	if err := root.Mkdir(private, 0o700); err != nil {
		return fileError(err, folder, "")
	}
	defer discard(root, private)
	stage := private + "/tree"
	if err := root.Mkdir(stage, 0o700); err != nil {
		return fileError(err, folder, "")
	}
	args := append([]string{
		"--extract", "--no-same-owner", "--no-same-permissions", "--no-overwrite-dir",
		"--directory=" + root.Name() + "/" + stage,
	}, archiveFlag(archive)...)
	ended, err := c.exec(ctx, call, archive, args)
	if err != nil {
		return err
	}
	if ended.Exit != 0 {
		return failure(archive, ended.Stderr)
	}
	if err := checkTree(root, stage, plan); err != nil {
		return err
	}
	if stop := stopped(ctx); stop != nil {
		return stop
	}
	for _, name := range plan.top {
		if err := place(root, stage+"/"+name, name); err != nil {
			return folderError(err, folder+"/"+name)
		}
	}
	return nil
}

// discard removes the private folder. tar can leave folders in it that refuse a removal.
func discard(root *os.Root, private string) {
	_ = fs.WalkDir(root.FS(), private, func(name string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			_ = root.Chmod(name, 0o700)
		}
		return nil
	})
	_ = root.RemoveAll(private)
}

// checkTree compares the type and the size of each entry with the listing.
func checkTree(root *os.Root, stage string, plan layout) error {
	// An archive can store a folder that its owner cannot enter. Open each one for the check, parents first.
	for _, name := range slices.Sorted(maps.Keys(plan.final)) {
		path := stage + "/" + name
		info, err := root.Lstat(path)
		if err != nil || !info.IsDir() || info.Mode().Perm()&0o700 == 0o700 {
			continue
		}
		if err := root.Chmod(path, info.Mode().Perm()|0o700); err != nil {
			return &RuntimeError{err}
		}
		// The deferred calls run in reverse order, so children come first.
		defer func() { _ = root.Chmod(path, info.Mode().Perm()) }()
	}
	for name, want := range plan.final {
		info, err := root.Lstat(stage + "/" + name)
		if err != nil {
			return &RuntimeError{err}
		}
		ok := false
		switch want.Kind {
		case KindFile, KindHardLink:
			ok = info.Mode().IsRegular() && info.Size() == want.Size
		case KindFolder:
			ok = info.IsDir()
		case KindSymlink:
			target, err := root.Readlink(stage + "/" + name)
			ok = err == nil && target == want.Target
		}
		if !ok {
			return broken("an extracted entry differs from the listing")
		}
	}
	return nil
}

// place moves one checked entry into the folder. A link and a rename to a filled folder both refuse to replace.
func place(root *os.Root, from, to string) error {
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
