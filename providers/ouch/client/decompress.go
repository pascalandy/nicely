package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// DecompressRequest describes the extraction of whole archives into one folder.
type DecompressRequest struct {
	Reading
	Folder        string
	Archives      []string
	Force, DryRun bool
	// Confirm asks before the replacement of existing files. Its error stops the call.
	Confirm func(path string) error
}

// DecompressResult describes the published members, or the plan of a dry run.
type DecompressResult struct {
	Formats []string
	// Items holds the paths of the members at the top of the folder.
	Items    []string
	Creates  bool
	Replaced int
	Totals
}

type extraction struct {
	DecompressRequest
	stems   []string
	formats []format
	// was holds the file that each member replaces, as the caller could know it.
	was map[string]state
	// since is the time of the first change that this run made. A file that changed later is not the one that --force allows.
	since int64
	// open holds the mode bits that the umask of the caller leaves.
	open fs.FileMode
}

// state is a file at one moment. Its change time moves with each write and each rename.
type state struct {
	info    fs.FileInfo
	changed int64
}

// stateOf gives an empty state without a file.
func stateOf(path string) state {
	info, err := os.Lstat(path)
	var st unix.Stat_t
	if err != nil || unix.Lstat(path, &st) != nil {
		return state{}
	}
	return state{info, st.Ctim.Nano()}
}

func (s state) same(path string) bool {
	now := stateOf(path)
	return now.info != nil && os.SameFile(s.info, now.info) && s.changed == now.changed
}

func under(folder, name string) string { return strings.TrimSuffix(folder, "/") + "/" + name }

// target finds whether the folder exists, and the folder that the command writes in.
func (r DecompressRequest) target() (parent string, creates bool, err error) {
	parent = r.Folder
	info, err := os.Stat(r.Folder)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(r.Folder); err == nil {
			return "", false, invalid("folder", "the folder is a broken link")
		}
		creates, parent = true, parentOf(r.Folder)
		info, err = os.Stat(parent)
	}
	if err != nil {
		return "", creates, invalid("folder", "%s", err)
	}
	if !info.IsDir() {
		return "", creates, invalid("folder", "the path is no folder")
	}
	if unix.Access(parent, unix.W_OK|unix.X_OK) != nil {
		return "", creates, fail(CodePermissionDenied, "permission_denied", parent)
	}
	return parent, creates, nil
}

// Decompress extracts each archive into a private folder, checks it whole, then publishes its members.
func (c Client) Decompress(ctx context.Context, call provider.Call, r DecompressRequest) (DecompressResult, error) {
	res := DecompressResult{Items: []string{}}
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	if trimmed := strings.TrimRight(r.Folder, "/"); trimmed != "" {
		r.Folder = trimmed
	}
	if err := r.prepare(); err != nil {
		return res, err
	}
	x := extraction{DecompressRequest: r, was: map[string]state{}}
	for _, path := range r.Archives {
		stem, f, err := r.archive(path)
		if err != nil {
			return res, err
		}
		x.stems, x.formats = append(x.stems, stem), append(x.formats, f)
		res.Formats = append(res.Formats, f.String())
	}
	parent, creates, err := r.target()
	if err != nil {
		return res, err
	}
	res.Creates = creates
	if r.DryRun {
		parent = os.TempDir()
	}
	work, err := workFolder(parent)
	if err != nil {
		return res, err
	}
	defer removeTree(work)
	x.since = stateOf(work).changed
	if err := os.Mkdir(work+"/umask", 0o777); err != nil {
		return res, err
	}
	x.open = stateOf(work + "/umask").info.Mode().Perm()
	all, err := x.extract(ctx, c, call, work)
	if err != nil {
		return res, err
	}
	res.Totals = all.Totals
	for _, m := range all.members {
		if !strings.Contains(m.name, "/") {
			res.Items = append(res.Items, under(r.Folder, m.name))
		}
	}
	if err := x.occupied(all); err != nil {
		return res, err
	}
	if res.Replaced = len(x.was); r.DryRun {
		return res, nil
	}
	if !creates {
		return res, x.publish(all, r.Folder)
	}
	// A new folder appears whole. rename(2) replaces only an empty folder, and os.Rename replaces none.
	whole := work + "/new"
	if err := os.Mkdir(whole, 0o777); err != nil {
		return res, err
	}
	if err := x.publish(all, whole); err != nil {
		return res, err
	}
	if err := os.Mkdir(r.Folder, 0o777); err != nil {
		return res, mapRace(r.Folder, err)
	}
	// stagedreplace: The preceding exclusive mkdir reserves the empty output directory.
	return res, mapRace(r.Folder, unix.Rename(whole, r.Folder))
}

// extract unpacks each archive and joins their trees. Two archives may share a folder, but no file.
func (x *extraction) extract(ctx context.Context, c Client, call provider.Call, work string) (tree, error) {
	var all tree
	seen := map[string]string{}
	for i, path := range x.Archives {
		dir := work + "/" + itoa(i)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return all, err
		}
		t, err := c.unpack(ctx, call, path, path, x.stems[i], x.formats[i], x.Reading, dir)
		if err != nil {
			return all, err
		}
		for _, m := range t.members {
			old, taken := seen[m.name]
			if taken && old == KindFolder && m.kind == KindFolder {
				continue
			}
			if taken {
				return all, invalid("archives", "two archives hold the member %s", m.name)
			}
			seen[m.name] = m.kind
			all.add(m)
		}
	}
	return all, nil
}

// occupied finds the files that the members replace, and asks once for all of them.
func (x *extraction) occupied(all tree) error {
	first := ""
	for _, m := range all.members {
		dst := under(x.Folder, m.name)
		info, err := os.Lstat(dst)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return invalid("folder", "%s", err)
		}
		if info.IsDir() != (m.kind == KindFolder) || info.Mode().Type()&^(fs.ModeDir|fs.ModeSymlink) != 0 {
			return invalid("kinds", "%s exists with another type", dst)
		}
		if info.IsDir() {
			continue
		}
		for _, path := range append(slices.Clone(x.Archives), x.PasswordFile) {
			if err := platform.CheckDistinctPaths(path, dst); err != nil {
				return invalid("folder", "%s", err)
			}
		}
		x.was[m.name] = stateOf(dst)
		if !x.DryRun && x.was[m.name].changed > x.since {
			return fail(CodeOutputConflict, "output_conflict", dst)
		}
		if first == "" {
			first = dst
		}
	}
	if first == "" || x.Force {
		return nil
	}
	if x.DryRun || x.Confirm == nil {
		return &OverwriteError{first}
	}
	return x.Confirm(first)
}

// publish puts each member in its place. It never follows a link inside the folder.
func (x *extraction) publish(all tree, folder string) error {
	var made []member
	for _, m := range all.members {
		dst := under(folder, m.name)
		var err error
		old := x.was[m.name]
		if m.kind == KindFile {
			// ouch gives a file the mode of the archive, also where the umask forbids it. A replaced file keeps its own mode.
			mode := m.mode & x.open
			if old.info != nil && old.info.Mode().IsRegular() {
				mode = old.info.Mode().Perm()
			}
			if err := os.Chmod(m.path, mode); err != nil {
				return err
			}
		}
		switch {
		case m.kind == KindFolder:
			info, lstat := os.Lstat(dst)
			if lstat == nil && info.IsDir() {
				continue
			}
			err = os.Mkdir(dst, 0o700)
			made = append(made, member{path: dst, mode: m.mode & x.open})
		case old.info != nil:
			if !old.same(dst) {
				return fail(CodeOutputConflict, "output_conflict", dst)
			}
			// stagedreplace: The preceding state check verifies identity and change time for files and symbolic links.
			err = os.Rename(m.path, dst)
		case m.kind == KindLink:
			err = os.Symlink(m.target, dst)
		default:
			// A hard link fails on an existing file, so no other writer loses its file.
			err = os.Link(m.path, dst)
		}
		if err != nil {
			return mapRace(dst, err)
		}
	}
	for _, m := range slices.Backward(made) {
		if err := os.Chmod(m.path, m.mode); err != nil {
			return err
		}
	}
	return nil
}

// mapRace maps a failure after the checks: a path that is taken now was free before.
func mapRace(path string, err error) error {
	if errors.Is(err, fs.ErrExist) || errors.Is(err, unix.ENOTEMPTY) {
		return fail(CodeOutputConflict, "output_conflict", path)
	}
	if errors.Is(err, fs.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	return err
}
