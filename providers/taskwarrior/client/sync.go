package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The local backends of task sync. The others need a server.
const (
	BackendFolder = "folder"
	BackendGit    = "git"
)

// serverFile is the file that a local sync shares between data folders.
const serverFile = "taskchampion-local-sync-server.sqlite3"

// remotes are the settings that each name a server. With --folder, an empty value turns each one off for the call.
var remotes = []string{"sync.server.url", "sync.server.origin", "sync.gcp.bucket", "sync.aws.bucket"}

// Sync is the result of one synchronization. Backlog counts the changes that still wait after it.
type Sync struct {
	Diff
	Backend string `json:"backend"`
	Sent    int    `json:"sent"`
	Backlog int    `json:"backlog"`
}

// on says whether task reads a value as true.
func on(value string) bool {
	switch strings.ToLower(value) {
	case "1", "y", "yes", "on", "true":
		return true
	}
	return false
}

// nearby says whether git reaches a remote without a server.
func nearby(remote string) bool {
	return strings.HasPrefix(remote, "/") || strings.HasPrefix(remote, "./") || strings.HasPrefix(remote, "../") || strings.HasPrefix(remote, "file:///")
}

// backend chooses the way to synchronize, and refuses each way that needs a server.
func (c Client) backend(ctx context.Context, call provider.Call, p Place, folder string) (string, []string, error) {
	if folder != "" {
		info, err := os.Stat(folder)
		if err != nil || !info.IsDir() {
			return "", nil, invalid("folder", "%s", folder)
		}
		args := []string{"rc.sync.git.local_path=", "rc.sync.local.server_dir=" + folder}
		for _, name := range remotes {
			args = append(args, "rc."+name+"=")
		}
		return BackendFolder, args, nil
	}
	all, err := c.settings(ctx, call, p)
	if err != nil {
		return "", nil, err
	}
	for _, name := range remotes {
		if lookup(all, name) != "" {
			return "", nil, fail(CodeSyncNeedsServer, "sync_needs_server", name)
		}
	}
	if dir := lookup(all, "sync.local.server_dir"); dir != "" {
		return c.backend(ctx, call, p, expand(dir))
	}
	if lookup(all, "sync.git.local_path") == "" {
		return "", nil, fail(CodeSyncNotConfigured, "sync_not_configured", "sync.*")
	}
	if remote := lookup(all, "sync.git.remote"); remote != "" && !nearby(remote) && !on(lookup(all, "sync.git.local_only")) {
		return "", nil, fail(CodeSyncNeedsServer, "sync_needs_server", "sync.git.remote")
	}
	for _, name := range []string{"sync.git.branch", "sync.encryption_secret"} {
		if lookup(all, name) == "" {
			return "", nil, fail(CodeSyncNotConfigured, "sync_not_configured", name)
		}
	}
	if git := lookup(all, "sync.git.git_path"); git != "" {
		return BackendGit, nil, checkFile(expand(git))
	}
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: "git", Manifest: c.Manifest}); problem != nil {
		return "", nil, &WrapError{*problem}
	}
	return BackendGit, nil, nil
}

// Sync exchanges changes with a folder or with a git repository of this machine.
// A dry run tries a folder on private copies. It leaves a git repository to execution, because task creates it.
func (c Client) Sync(ctx context.Context, call provider.Call, w Write, folder string) (Sync, error) {
	p, err := c.locate(ctx, call, w.Place)
	if err != nil {
		return Sync{}, err
	}
	w.Place = p
	kind, args, err := c.backend(ctx, call, p, folder)
	if err != nil {
		return Sync{}, err
	}
	s := Sync{Backend: kind}
	if hasDatabase(p) {
		stats, err := c.Stats(ctx, call, p, nil)
		if err != nil {
			return Sync{}, err
		}
		s.Sent = stats["sync_backlog"]
	}
	before, err := c.all(ctx, call, p)
	if err != nil {
		return Sync{}, err
	}
	run := func(p Place, args []string) error {
		if _, err := c.text(ctx, call, p, append(args, "sync")...); err != nil {
			return err
		}
		after, err := c.all(ctx, call, p)
		if err != nil {
			return err
		}
		stats, err := c.Stats(ctx, call, p, nil)
		if err != nil {
			return err
		}
		s.Diff, s.Backlog = compare(before, after), stats["sync_backlog"]
		if s.Backlog != 0 {
			return fail(CodeSyncFailed, "sync_failed", kind)
		}
		return nil
	}
	if kind == BackendFolder {
		shared := strings.TrimPrefix(args[1], "rc.sync.local.server_dir=")
		if err := platform.CheckDistinctPaths(filepath.Join(shared, serverFile), filepath.Join(p.Data, database)); err != nil {
			return Sync{}, invalid("folder", "%s", shared)
		}
		err = private(func(dir string) error {
			data, server := filepath.Join(dir, "data"), filepath.Join(dir, "server")
			for _, d := range []string{data, server} {
				if err := os.Mkdir(d, 0o700); err != nil {
					return err
				}
			}
			if err := copyData(p.Data, data); err != nil {
				return err
			}
			for _, suffix := range []string{"", "-wal"} {
				if err := copyFile(filepath.Join(shared, serverFile+suffix), filepath.Join(server, serverFile+suffix)); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			tried := append([]string{}, args...)
			tried[1] = "rc.sync.local.server_dir=" + server
			return run(Place{Data: data, RC: p.RC}, tried)
		})
	} else {
		s.Diff, s.Backlog = compare(before, before), s.Sent
	}
	if err != nil || w.Dry {
		return s, err
	}
	return s, run(p, args)
}
