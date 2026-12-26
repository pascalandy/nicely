package client

import (
	"context"
	"os"
	"path"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/provider"
)

// ExtractRequest describes the extraction of archives into one folder.
type ExtractRequest struct {
	Folder, Format string
	Archives       []string
	Members        []string
	// Subdir makes a folder for each archive, also for an archive with one item.
	Subdir bool
	// Direct puts the members in the folder itself, as atool --extract-to does.
	Direct bool
	DryRun bool
}

// ExtractResult describes the published items, or the plan of a dry run.
type ExtractResult struct {
	// Items holds the path of each item at the top of the folder.
	Items []string
	// Wrapped counts the folders that atool made for an archive.
	Wrapped int
	Creates bool
	Totals
}

// Extract runs every archive in a private folder, checks all of them, then publishes the items.
func (c Client) Extract(ctx context.Context, call provider.Call, r ExtractRequest) (ExtractResult, error) {
	res := ExtractResult{Items: []string{}}
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	var archives []archive
	for _, path := range r.Archives {
		a, err := c.open(ctx, call, path, r.Format)
		if err != nil {
			return res, err
		}
		archives = append(archives, a)
	}
	folder, parent, creates, err := target(r.Folder)
	if err != nil {
		return res, err
	}
	if res.Creates = creates; r.DryRun {
		parent = os.TempDir()
	}
	work, err := workFolder(parent)
	if err != nil {
		return res, err
	}
	defer removeTree(work)
	var trees []unpacked
	taken := map[string]bool{}
	for i, a := range archives {
		out := work + "/" + strconv.Itoa(i)
		if err := os.Mkdir(out, 0o700); err != nil {
			return res, err
		}
		t, err := c.unpack(ctx, call, a, r, out)
		if err != nil {
			return res, err
		}
		res.Join(t.Totals)
		for _, m := range t.top() {
			if taken[m.name] {
				return res, invalid("archives", "two archives give the item %s", m.name)
			}
			taken[m.name] = true
			dst := strings.TrimSuffix(folder, "/") + "/" + m.name
			if _, err := os.Lstat(dst); err == nil && !creates {
				return res, fail(CodeOutputExists, "output_exists", dst)
			}
			res.Items = append(res.Items, dst)
		}
		trees = append(trees, t)
		if t.wrapped {
			res.Wrapped++
		}
	}
	if r.DryRun {
		return res, nil
	}
	return res, publish(trees, res.Items, folder, creates)
}

// target finds the folder that receives the items, and the folder for the private work beside it.
func target(folder string) (name, parent string, creates bool, err error) {
	if name = strings.TrimRight(folder, "/"); name == "" {
		name = folder
	}
	info, err := os.Stat(name)
	parent = name
	if err != nil {
		if _, link := os.Lstat(name); link == nil {
			return name, "", false, invalid("folder", "the folder is a broken link")
		}
		creates, parent = true, "."
		if at := strings.LastIndexByte(name, '/'); at >= 0 {
			parent = name[:at+1]
		}
		info, err = os.Stat(parent)
	}
	if err != nil {
		return name, "", creates, invalid("folder", "%s", err)
	}
	if !info.IsDir() {
		return name, "", creates, invalid("folder", "the path is no folder")
	}
	if unix.Access(parent, unix.W_OK|unix.X_OK) != nil {
		return name, "", creates, fail(CodePermissionDenied, "permission_denied", parent)
	}
	return name, parent, creates, nil
}

type unpacked struct {
	tree
	wrapped bool
}

// unpack extracts one archive into an empty private folder, and compares the result with the listing.
func (c *Client) unpack(ctx context.Context, call provider.Call, a archive, r ExtractRequest, out string) (unpacked, error) {
	var res unpacked
	pick, err := selection{files: 1}, error(nil)
	if a.f.stream() {
		if len(r.Members) > 0 {
			return res, fail(CodeUnsupported, "no_members", a.path)
		}
	} else if pick, err = c.choose(ctx, call, a, r.Members); err != nil {
		return res, err
	}
	args := append([]string{"--format=" + a.f.name, "--", a.abs}, pick.args...)
	switch {
	case r.Direct:
		_, err = c.run(ctx, call, a.path, nil, append([]string{"--quiet", "--extract-to=" + out}, args...)...)
	case r.Subdir && !a.f.stream():
		args = append([]string{"--subdir"}, args...)
		fallthrough
	default:
		err = within(out, func() error {
			_, err := c.run(ctx, call, a.path, nil, append([]string{"--quiet", "--extract"}, args...)...)
			return err
		})
	}
	if err != nil {
		return res, err
	}
	if res.tree, err = scan(out); err != nil {
		return res, err
	}
	if res.Files+res.Links != pick.files {
		return res, errShape(a.path, "the listing names %d files and links, and %d came out", pick.files, res.Files+res.Links)
	}
	if top := res.top(); !r.Direct {
		if len(top) != 1 {
			return res, errShape(a.path, "atool gave %d items and not one", len(top))
		}
		res.wrapped = !a.f.stream() && (r.Subdir || len(pick.roots) > 1)
	}
	return res, res.modes(out)
}

// selection is what one extraction takes from an archive.
type selection struct {
	args []string
	// files counts the files and links that must come out.
	files int
	// roots holds the chosen names at the root.
	roots map[string]bool
	// link is a chosen link of any kind, which has no content of its own.
	link string
}

// choose lists the archive, checks it, and finds the chosen members. A chosen folder brings its files.
func (c *Client) choose(ctx context.Context, call provider.Call, a archive, members []string) (selection, error) {
	pick := selection{roots: map[string]bool{}}
	for _, m := range members {
		if err := a.f.checkMember(m); err != nil {
			return pick, err
		}
	}
	entries, err := c.list(ctx, call, a)
	if err != nil {
		return pick, err
	}
	if err := a.safe(entries); err != nil {
		return pick, err
	}
	files, found := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		name := path.Clean(e.Name)
		if name == "." {
			continue
		}
		chosen := len(members) == 0
		for _, m := range members {
			if want := path.Clean(m); want == name || strings.HasPrefix(name, want+"/") {
				chosen, found[m] = true, true
			}
		}
		if !chosen || (len(members) > 0 && e.Kind == KindFolder) {
			continue
		}
		root, _, _ := strings.Cut(name, "/")
		pick.roots[root] = true
		if e.Kind == KindFolder {
			continue
		}
		if len(members) > 0 && !files[name] {
			if err := a.f.checkMember(e.Name); err != nil {
				return pick, err
			}
			if a.f.shape == "cpio" && strings.Contains(name, "/") {
				return pick, fail(CodeUnsupported, "no_cpio_member", a.path)
			}
			pick.args = append(pick.args, e.Name)
			if e.Kind == KindLink || e.Kind == KindHardlink {
				pick.link = e.Name
			}
			if e.Kind == KindHardlink && !files[path.Clean(e.Target)] {
				return pick, noContent(a.path, e.Name)
			}
		}
		files[name] = true
	}
	for _, m := range members {
		if !found[m] {
			e := fail(CodeMemberNotFound, "member_not_found", a.path)
			e.Detail = m
			return pick, e
		}
	}
	if len(pick.roots) == 0 {
		return pick, fail(CodeUnsupported, "no_files", a.path)
	}
	pick.files = len(files)
	return pick, nil
}

func noContent(archive, member string) error {
	e := fail(CodeUnsupported, "no_content", archive)
	e.Detail = member
	return e
}

// modes applies the umask of the caller, which three helpers ignore. A folder that atool made gets the default mode.
func (t *unpacked) modes(out string) error {
	// The probe lies beside the folder, whose names all belong to the archive.
	probe := out + ".umask"
	if err := os.Mkdir(probe, 0o777); err != nil {
		return err
	}
	info, err := os.Stat(probe)
	if err != nil {
		return err
	}
	if err := os.Remove(probe); err != nil {
		return err
	}
	for i, m := range t.members {
		if m.kind == KindLink {
			continue
		}
		if m.kind == KindFolder && t.wrapped && path.Dir(m.name) == "." {
			m.mode = 0o777
		}
		m.mode &= info.Mode().Perm()
		t.members[i] = m
	}
	return nil
}
