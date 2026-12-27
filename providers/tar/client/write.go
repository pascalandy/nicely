package client

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Target is the file that a command writes.
type Target struct {
	Output        string
	Force, DryRun bool
}

// Written reports a file that was written or planned. A plan has no counts.
type Written struct {
	Output       string
	Overwrite    bool
	BytesWritten int64
	// Entries counts the members of the new archive. Changed counts those added or removed.
	Entries, Changed int
}

func (t Target) open() (platform.FileOutput, Written, error) {
	out := platform.FileOutput{Path: t.Output, Replace: t.Force}
	if err := out.Check(); err != nil {
		return out, Written{}, outputError(err, t.Output, BadOutput)
	}
	_, err := os.Lstat(t.Output)
	return out, Written{Output: t.Output, Overwrite: err == nil}, nil
}

// CreateRequest describes a new archive.
type CreateRequest struct {
	Target
	Paths, Excludes []string
	Format          string
}

// Create stores files in a new archive.
func (c Client) Create(ctx context.Context, call provider.Call, req CreateRequest) (Written, error) {
	if err := c.readyToWrite(ctx, call, req.Target); err != nil {
		return Written{}, err
	}
	out, result, err := req.open()
	if err != nil {
		return Written{}, err
	}
	excludes := len(req.Excludes) > 0
	if req.DryRun {
		_, _, err := readSources(ctx, req.Paths, req.Output, excludes)
		return result, err
	}
	args := []string{"--create", "--format=" + req.Format, "--sort=name"}
	for _, pattern := range req.Excludes {
		args = append(args, "--exclude="+pattern)
	}
	var sources []source
	var count int
	produce := func(stage string) error {
		// The sources are read here, so Publish notices another writer of the output from the start.
		if sources, count, err = readSources(ctx, req.Paths, req.Output, excludes); err != nil {
			return err
		}
		return c.change(ctx, call, req.Output, stage, args, sources)
	}
	result.BytesWritten, err = out.Publish(produce, func(r io.Reader) error {
		members, err := decodeResult(ctx, r)
		if err != nil {
			return err
		}
		result.Entries, result.Changed = len(members), len(members)
		if !excludes && len(members) != count {
			return refuse(InputChanged, req.Paths[0])
		}
		return checkAdded(ctx, members, sources)
	})
	return result, publishError(ctx, err, req.Output)
}

// ChangeRequest describes a changed copy of an archive. The archive itself changes only as the output.
type ChangeRequest struct {
	Target
	Archive string
	// Names holds the paths to add, or the members to delete.
	Names []string
}

// Append copies an archive and adds files at its end.
func (c Client) Append(ctx context.Context, call provider.Call, req ChangeRequest) (Written, error) {
	return c.add(ctx, call, req, "--append")
}

// Update copies an archive and adds the files that are newer than their copy in it.
func (c Client) Update(ctx context.Context, call provider.Call, req ChangeRequest) (Written, error) {
	return c.add(ctx, call, req, "--update")
}

func (c Client) add(ctx context.Context, call provider.Call, req ChangeRequest, operation string) (Written, error) {
	if err := c.readyToWrite(ctx, call, req.Target); err != nil {
		return Written{}, err
	}
	var sources []source
	var count int
	return c.rewrite(ctx, call, req, func([]member) (edit, error) {
		var err error
		sources, count, err = readSources(ctx, req.Names, req.Output, false)
		return edit{args: []string{operation}, sources: sources}, err
	}, func(old, members []member) (int, error) {
		if len(members) < len(old) || !slices.Equal(members[:len(old)], old) {
			return 0, broken("the earlier members changed")
		}
		added := members[len(old):]
		if operation == "--append" && len(added) != count {
			return 0, refuse(InputChanged, req.Names[0])
		}
		return len(added), checkAdded(ctx, added, sources)
	})
}

// Concatenate copies an archive and adds the members of another one.
func (c Client) Concatenate(ctx context.Context, call provider.Call, req ChangeRequest, other string) (Written, error) {
	if err := c.readyToWrite(ctx, call, req.Target); err != nil {
		return Written{}, err
	}
	var more []member
	return c.rewrite(ctx, call, req, func([]member) (edit, error) {
		if platform.CheckDistinctPaths(other, req.Output) != nil {
			return edit{}, refuse(SamePath, req.Output)
		}
		var err error
		if err = checkArchive(other); err == nil {
			more, err = readArchive(ctx, other, other)
		}
		return edit{args: []string{"--concatenate"}, sources: []source{{path: other}}}, err
	}, func(old, members []member) (int, error) {
		if !slices.Equal(members, slices.Concat(old, more)) {
			return 0, broken("the joined archive differs from its parts")
		}
		return len(more), nil
	})
}

// Delete copies an archive without the named members. The name of a folder also removes what it holds.
func (c Client) Delete(ctx context.Context, call provider.Call, req ChangeRequest) (Written, error) {
	if err := c.readyToWrite(ctx, call, req.Target); err != nil {
		return Written{}, err
	}
	var kept []member
	return c.rewrite(ctx, call, req, func(old []member) (edit, error) {
		var err error
		if kept, err = without(old, req.Names); err != nil {
			return edit{}, err
		}
		names := make([]source, len(req.Names))
		for i, name := range req.Names {
			names[i].path = strings.TrimRight(name, "/")
		}
		return edit{args: []string{"--delete", "--no-wildcards"}, sources: names}, nil
	}, func(old, members []member) (int, error) {
		if !slices.Equal(members, kept) {
			// GNU tar damages some archives, such as one with a sparse file in the pax format.
			return 0, refuse(DeleteLimit, req.Archive)
		}
		return len(old) - len(kept), nil
	})
}

// without returns the members that stay. It refuses to remove the content that a kept hard link needs.
func without(old []member, names []string) ([]member, error) {
	used := map[string]bool{}
	kept := []member{}
	for _, m := range old {
		gone := false
		for _, name := range names {
			name = strings.TrimRight(name, "/")
			if name != "" && (m.key() == name || strings.HasPrefix(m.name, name+"/")) {
				gone, used[name] = true, true
			}
		}
		if !gone {
			kept = append(kept, m)
		}
	}
	for _, name := range names {
		if !used[strings.TrimRight(name, "/")] {
			return nil, refuse(MemberNotFound, name)
		}
	}
	had, has := targets(old), targets(kept)
	for _, m := range kept {
		if m.kind == '1' && had[m.link] && !has[m.link] {
			return nil, refuse(MemberLinked, m.link)
		}
	}
	return kept, nil
}

func targets(members []member) map[string]bool {
	names := map[string]bool{}
	for _, m := range members {
		if m.kind != '1' {
			names[m.name] = true
		}
	}
	return names
}

// edit is one change by tar. The paths of sources follow the options.
type edit struct {
	args    []string
	sources []source
}

// rewrite changes a private copy of the archive, checks it, and publishes it.
func (c Client) rewrite(ctx context.Context, call provider.Call, req ChangeRequest,
	plan func(old []member) (edit, error), check func(old, members []member) (int, error),
) (Written, error) {
	if err := checkArchive(req.Archive); err != nil {
		return Written{}, err
	}
	out, result, err := req.open()
	if err != nil {
		return Written{}, err
	}
	var old []member
	prepare := func(path string) (edit, error) {
		if old, err = readArchive(ctx, path, req.Archive); err != nil {
			return edit{}, err
		}
		return plan(old)
	}
	if req.DryRun {
		_, err := prepare(req.Archive)
		return result, err
	}
	produce := func(stage string) error {
		if err := copyFile(ctx, req.Archive, stage); err != nil {
			return fileError(err, req.Archive, "")
		}
		// The copy is read, so a later change of the archive cannot mix two states.
		change, err := prepare(stage)
		if err != nil {
			return err
		}
		return c.change(ctx, call, req.Archive, stage, change.args, change.sources)
	}
	result.BytesWritten, err = out.Publish(produce, func(r io.Reader) error {
		members, err := decodeResult(ctx, r)
		if err != nil {
			return err
		}
		result.Entries = len(members)
		result.Changed, err = check(old, members)
		return err
	})
	return result, publishError(ctx, err, req.Output)
}

// decodeResult reads an archive that tar wrote. A damaged one is a failure of tar, and not of the input.
func decodeResult(ctx context.Context, r io.Reader) ([]member, error) {
	members, err := decodeAll(contextReader{ctx, r}, "")
	var damaged *SubjectError
	if errors.As(err, &damaged) {
		return nil, broken(damaged.Error())
	}
	return members, err
}

func copyFile(ctx context.Context, from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, contextReader{ctx, in}); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// exitAborted is how the runner reports SIGABRT. tar 1.35 aborts when it deletes from some pax archives with a sparse file.
const exitAborted = 134

// change runs one writing operation on the private archive.
func (c Client) change(ctx context.Context, call provider.Call, input, stage string, options []string, sources []source) error {
	args := append(slices.Clone(options), archiveFlag(stage)...)
	args = append(args, "--no-unquote", "--")
	for _, s := range sources {
		args = append(args, s.path)
	}
	ended, err := c.exec(ctx, call, input, args)
	if err != nil {
		return err
	}
	if ended.Exit == exitAborted && options[0] == "--delete" {
		return refuse(DeleteLimit, input)
	}
	if ended.Exit != 0 {
		return failure(input, ended.Stderr)
	}
	// tar exits 0 when it skips a socket.
	return diagnose(input, ended.Stderr)
}

func publishError(ctx context.Context, err error, path string) error {
	if err == nil {
		return nil
	}
	if stop := stopped(ctx); stop != nil {
		return stop
	}
	return outputError(err, path, "")
}
