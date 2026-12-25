package client

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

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
	Paths []string
	All   bool
	// Groups and Types filter by device group and filesystem type.
	OnlyGroups, HideGroups []string
	OnlyTypes, HideTypes   []string
	// OnlyMounts and HideMounts hold mount points, with * and ? as wildcards.
	OnlyMounts, HideMounts []string
	Sort                   string
}

// Found holds the selected mounts, in order.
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
	}
}

func (c Client) run(ctx context.Context, call provider.Call, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(args...))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	if ended.Exit != 0 {
		return wrap.Ended{}, runtimeError()
	}
	return ended, nil
}

// locate checks a path, and resolves its links.
func locate(path string) (place, error) {
	resolved, err := filepath.EvalSymlinks(path)
	var given string
	if err == nil {
		given, err = filepath.Abs(path)
	}
	if err == nil {
		resolved, err = filepath.Abs(resolved)
	}
	switch {
	case errors.Is(err, fs.ErrPermission):
		return place{}, &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: path}
	case err != nil:
		return place{}, &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: path}
	}
	return place{given, resolved}, nil
}

// List returns at most limit filesystems that q selects.
func (c Client) List(ctx context.Context, call provider.Call, q Query, limit int) (Found, error) {
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Found{}, &WrapOutcomeError{Outcome: *problem}
	}
	places := make([]place, 0, len(q.Paths))
	for _, path := range q.Paths {
		at, err := locate(path)
		if err != nil {
			return Found{}, err
		}
		places = append(places, at)
	}
	found, err := c.Mounts(ctx, call)
	if err != nil {
		return Found{}, err
	}
	found.Mounts = q.apply(found.Mounts, places)
	if len(found.Mounts) > limit {
		found.Mounts, found.Truncated = found.Mounts[:limit], true
	}
	return found, nil
}

// Mounts returns every mounted device that duf reads. duf names a mount that it
// cannot read with its table only, so Mounts runs both and leaves the table.
func (c Client) Mounts(ctx context.Context, call provider.Call) (Found, error) {
	found := Found{UnreadableSamples: []string{}}
	table, err := c.run(ctx, call, "-warnings", "-all", "-style=ascii")
	if err != nil {
		return Found{}, err
	}
	for line := range strings.Lines(strings.ToValidUTF8(string(table.Stderr), "\uFFFD")) {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		found.Unreadable++
		if len(found.UnreadableSamples) < maxSamples {
			found.UnreadableSamples = append(found.UnreadableSamples, line)
		}
	}
	list, err := c.run(ctx, call, "-json")
	if err != nil {
		return Found{}, err
	}
	found.Mounts, err = decode(list.Stdout)
	return found, err
}
