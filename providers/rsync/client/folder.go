package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/provider"
)

// checkOutputFolder refuses a path that exists, and a new folder inside one of the inputs.
func checkOutputFolder(output string, inputs ...string) error {
	if _, err := os.Lstat(strings.TrimRight(output, "/")); err == nil {
		return coded(CodeOutputExists, output)
	}
	to, err := newFolder(output)
	if to == "" {
		return err
	}
	for _, input := range inputs {
		from, inputErr := absolute(input)
		if inputErr != nil {
			return mapPath(input, "folder", inputErr)
		}
		if within(from, to) {
			return usage("overlap", "one folder holds the other")
		}
	}
	return err
}

// publishFolder runs produce on a private folder beside the output. The output then appears whole, or not at all.
func publishFolder(output string, produce func(stage string) error) error {
	output = localArg(strings.TrimRight(output, "/"))
	parent, _ := parentOf(output)
	work := parent + ".ncly-" + rand.Text()
	if err := os.Mkdir(work, 0o700); err != nil {
		return mapPublish(output, err)
	}
	defer removeTree(work)
	stage := work + "/new"
	if err := os.Mkdir(stage, 0o777); err != nil {
		return mapPublish(output, err)
	}
	if err := produce(stage); err != nil {
		return err
	}
	info, err := os.Lstat(stage)
	if err != nil {
		return drift(err.Error())
	}
	// A rename changes the ".." entry of the folder, so the folder itself must be writable.
	mode := info.Mode().Perm()
	if mode&0o200 == 0 {
		if err := os.Chmod(stage, mode|0o200); err != nil {
			return drift(err.Error())
		}
	}
	if err := os.Mkdir(output, 0o700); err != nil {
		return raced(output, err)
	}
	// rename(2) replaces only an empty folder, so a file that another program adds here stays.
	// stagedreplace: The preceding exclusive mkdir reserves the empty output directory.
	if err := unix.Rename(stage, output); err != nil {
		_ = os.Remove(output)
		return raced(output, err)
	}
	if mode&0o200 == 0 {
		if err := os.Chmod(output, mode); err != nil {
			return drift(err.Error())
		}
	}
	return nil
}

func raced(path string, err error) error {
	if errors.Is(err, fs.ErrExist) || errors.Is(err, unix.ENOTEMPTY) || errors.Is(err, unix.ENOTDIR) {
		return coded(CodeOutputConflict, path)
	}
	return mapPublish(path, err)
}

// removeTree removes a private folder, even when the copy of a read-only folder is in it.
func removeTree(dir string) {
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, _ error) error {
		if entry != nil && entry.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
}

// files visits each regular file of a folder by its name inside it.
func files(folder string, visit func(name string, info fs.FileInfo)) error {
	root := folderArg(folder)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		info, err := entry.Info()
		if err == nil {
			name, _ := filepath.Rel(root, path)
			visit(name, info)
		}
		return err
	})
	if err != nil {
		return mapPath(folder, "folder", err)
	}
	return nil
}

func folderSize(folder string) (total int64, err error) {
	err = files(folder, func(_ string, info fs.FileInfo) { total += info.Size() })
	return total, err
}

// Snapshot counts the files of a new folder that share their content with the previous one, and the copied ones.
type Snapshot struct {
	Linked, Copied, Skipped int
	Bytes                   int64
}

// Snapshot copies a folder to a new one. A file that did not change since previous becomes a hard link to it.
func (c Client) Snapshot(ctx context.Context, call provider.Call, source, previous, output string, t Transfer) (Snapshot, error) {
	if err := c.check(ctx, call); err != nil {
		return Snapshot{}, err
	}
	from, err := checkSource(source)
	if err != nil {
		return Snapshot{}, err
	}
	base, err := checkSource(previous)
	if err != nil {
		return Snapshot{}, err
	}
	if from == base {
		// A link to a file of the source would change with it.
		return Snapshot{}, usage("overlap", "the previous snapshot is the source itself")
	}
	if err := checkOutputFolder(output, source, previous); err != nil {
		return Snapshot{}, err
	}
	flags, err := t.flags()
	if err != nil {
		return Snapshot{}, err
	}
	link := append([]string{"--link-dest=" + base}, flags...)
	planned, err := c.snapshotPlan(ctx, call, source, base, output, link)
	if err != nil || t.DryRun {
		return planned, err
	}
	result := Snapshot{Skipped: planned.Skipped}
	err = publishFolder(output, func(stage string) error {
		if err := c.transfer(ctx, call, source, stage, link, flags); err != nil {
			var known *Error
			if errors.As(err, &known) {
				known.Path = output
			}
			return err
		}
		return files(stage, func(name string, info fs.FileInfo) {
			// rsync copies where the file system refuses a link, so only the inode tells.
			if old, err := os.Lstat(base + "/" + name); err == nil && os.SameFile(old, info) {
				result.Linked++
				return
			}
			result.Copied++
			result.Bytes += info.Size()
		})
	})
	if err != nil {
		return Snapshot{}, err
	}
	return result, nil
}

func (c Client) snapshotPlan(ctx context.Context, call provider.Call, source, previous, output string, link []string) (Snapshot, error) {
	// The second --itemize-changes also reports each unchanged file.
	args := append([]string{"--dry-run", "--itemize-changes"}, tree(link, source, output)...)
	ended, err := c.exec(ctx, call, source, args...)
	if err != nil {
		return Snapshot{}, err
	}
	if ended.Exit != 0 {
		return Snapshot{}, mapFailure(source, ended)
	}
	items, skipped, err := parseItems(ended.Stdout)
	if err != nil {
		return Snapshot{}, err
	}
	linkable, err := sameDevice(previous, output)
	if err != nil {
		return Snapshot{}, err
	}
	result := Snapshot{Skipped: skipped}
	for _, i := range items {
		switch {
		case i.code[1] != 'f':
		case i.code[0] == 'h' && linkable:
			result.Linked++
		default:
			result.Copied++
			result.Bytes += i.size
		}
	}
	return result, nil
}

// sameDevice reports whether a file of previous can get a hard link in the folder of output.
// The plan of rsync does not look at that. The run then copies each file.
func sameDevice(previous, output string) (bool, error) {
	parent, _ := parentOf(output)
	var from, to unix.Stat_t
	if err := errors.Join(unix.Stat(previous, &from), unix.Stat(parent, &to)); err != nil {
		return false, drift(err.Error())
	}
	return from.Dev == to.Dev, nil
}
