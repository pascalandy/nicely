package platform

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

type outputKey struct{}

type preparedOutputs struct {
	before    map[string]fs.FileInfo
	mu        sync.Mutex
	leftovers []string
}

// PrepareOutputs carries the request's original destinations across probes and confirmation.
// List files explicitly and supply directories only for names chosen by the tool.
// A destination missing from this snapshot must still be absent when published.
func PrepareOutputs(ctx context.Context, files []string, dirs ...string) (context.Context, error) {
	p := &preparedOutputs{before: make(map[string]fs.FileInfo)}
	for _, path := range files {
		if path == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return ctx, err
		}
		info, err := os.Stat(resolved)
		if err != nil {
			return ctx, err
		}
		p.before[resolved] = info
	}
	for _, dir := range dirs {
		entries, err := OutputEntries(dir)
		if err != nil {
			return ctx, err
		}
		if len(entries) == 0 {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return ctx, err
		}
		for name, info := range entries {
			p.before[filepath.Join(resolved, name)] = info
		}
	}
	return context.WithValue(ctx, outputKey{}, p), nil
}

func (p *preparedOutputs) check(f StagedFile) error {
	if p == nil {
		return nil
	}
	path, err := filepath.EvalSymlinks(f.Path)
	if errors.Is(err, fs.ErrNotExist) && f.Before == nil {
		// A removed output must not be silently recreated.
		dir, base := filepath.Split(f.Path)
		if dir == "" {
			dir = "."
		}
		parent, e := filepath.EvalSymlinks(dir)
		if e != nil {
			return e
		}
		path = filepath.Join(parent, base)
	} else if err != nil {
		return err
	}
	old := p.before[path]
	if old == nil && f.Before == nil {
		return nil
	}
	if old == nil || f.Before == nil || !Unchanged(old, f.Before) {
		return &os.PathError{Op: "publish", Path: f.Path, Err: ErrOutputChanged}
	}
	return nil
}

// CleanupPaths lists files left after a successful publication.
func CleanupPaths(ctx context.Context) []string {
	p, _ := ctx.Value(outputKey{}).(*preparedOutputs)
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.leftovers...)
}

// CleanupStage removes a private directory and records a warning when it remains.
func CleanupStage(ctx context.Context, dir string) {
	if err := os.RemoveAll(dir); err != nil {
		p, _ := ctx.Value(outputKey{}).(*preparedOutputs)
		if p != nil {
			p.record(dir)
		}
	}
}

func (p *preparedOutputs) record(path string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.leftovers = append(p.leftovers, path)
}
