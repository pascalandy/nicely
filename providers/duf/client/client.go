package client

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// runTimeout bounds each run, because a dead network mount can block duf.
	runTimeout  = 30 * time.Second
	outputLimit = 32_000_000
	maxSamples  = 20
)

// Client runs duf through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Query selects filesystems. Its zero value matches what duf shows by default.
type Query struct {
	Paths  []string
	All    bool
	Inodes bool
	// Groups and Types filter by device group and filesystem type.
	OnlyGroups, HideGroups []string
	OnlyTypes, HideTypes   []string
	// OnlyMounts and HideMounts hold mount points, with * and ? as wildcards.
	OnlyMounts, HideMounts []string
	Sort                   string
}

// Found holds the selected mounts, in the order of duf.
type Found struct {
	Mounts    []Mount
	Truncated bool
	// Unreadable counts the mounts that duf left out with a warning.
	Unreadable        int
	UnreadableSamples []string
}

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{
		Name: "duf", Args: args, Manifest: c.Manifest, OutputLimit: outputLimit, Timeout: runTimeout,
		// This variable would add color codes to the table.
		Env: map[string]string{"CLICOLOR_FORCE": "0"},
	}
}

func (c Client) run(ctx context.Context, call provider.Call, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(args...))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return wrap.Ended{}, mapFailure(ended.Stdout)
	}
	return ended, nil
}

// pathArg checks a path as duf reads it, and keeps a leading dash from
// becoming an option. duf cleans <link>/.. as text, so such a path is resolved first.
func pathArg(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	switch {
	case errors.Is(err, fs.ErrPermission):
		return "", &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	case err != nil:
		return "", &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	}
	if slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..") {
		path = resolved
	}
	return platform.FileArg(path), nil
}

// tableArgs builds the call whose table holds the selection.
func (q Query) tableArgs(paths []string) []string {
	args := []string{"-warnings", "-style=ascii", "-theme=ansi", "-width=" + tableWidth, "-output=mountpoint,type,filesystem"}
	if q.All {
		args = append(args, "-all")
	}
	if q.Inodes {
		args = append(args, "-inodes")
	}
	for _, option := range []struct {
		name   string
		values []string
	}{{"only", q.OnlyGroups}, {"hide", q.HideGroups}, {"only-fs", q.OnlyTypes}, {"hide-fs", q.HideTypes}} {
		if len(option.values) > 0 {
			args = append(args, "-"+option.name+"="+strings.Join(option.values, ","))
		}
	}
	if q.Sort != "" {
		args = append(args, "-sort="+q.Sort)
	}
	return append(append(args, "--"), paths...)
}

// List returns at most limit filesystems that q selects. duf applies the
// selection to its table only, and gives exact numbers with -json only, so
// List joins the two.
func (c Client) List(ctx context.Context, call provider.Call, q Query, limit int) (Found, error) {
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Found{}, &WrapOutcomeError{Outcome: *problem}
	}
	paths := make([]string, 0, len(q.Paths))
	for _, path := range q.Paths {
		arg, err := pathArg(path)
		if err != nil {
			return Found{}, err
		}
		paths = append(paths, arg)
	}
	table, found, err := c.table(ctx, call, q, paths)
	if err != nil {
		return Found{}, err
	}
	mounts, err := c.measure(ctx, call)
	if err != nil {
		return Found{}, err
	}
	selection, err := selected(table, mounts)
	if err != nil {
		return Found{}, err
	}
	found.Mounts = filterMounts(onTop(selection, mounts, len(paths) > 0), q.OnlyMounts, q.HideMounts)
	if len(found.Mounts) > limit {
		found.Mounts, found.Truncated = found.Mounts[:limit], true
	}
	return found, nil
}

// Mounts returns every mounted device that duf reads. duf warns with its table
// only, so Mounts runs both.
func (c Client) Mounts(ctx context.Context, call provider.Call) (Found, error) {
	_, found, err := c.table(ctx, call, Query{All: true}, nil)
	if err != nil {
		return Found{}, err
	}
	found.Mounts, err = c.measure(ctx, call)
	return found, err
}

// measure reads the exact numbers of every mount.
func (c Client) measure(ctx context.Context, call provider.Call) ([]Mount, error) {
	ended, err := c.run(ctx, call, "-json")
	if err != nil {
		return nil, err
	}
	return decode(ended.Stdout)
}

// table returns the table of q, and a Found with the mounts that duf could not read.
func (c Client) table(ctx context.Context, call provider.Call, q Query, paths []string) ([]byte, Found, error) {
	found := Found{UnreadableSamples: []string{}}
	ended, err := c.run(ctx, call, q.tableArgs(paths)...)
	if err != nil {
		return nil, found, err
	}
	for line := range strings.Lines(strings.ToValidUTF8(string(ended.Stderr), "\uFFFD")) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		found.Unreadable++
		if len(found.UnreadableSamples) < maxSamples {
			found.UnreadableSamples = append(found.UnreadableSamples, line)
		}
	}
	return ended.Stdout, found, nil
}
