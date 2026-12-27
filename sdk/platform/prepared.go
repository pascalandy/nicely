package platform

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type outputKey struct{}

type preparedOutputs struct {
	before    map[string]fs.FileInfo
	entries   map[string]fs.FileInfo
	requested map[string]string
	mu        sync.Mutex
	leftovers []string
}

// PrepareOutputs carries the request's original destinations across probes and confirmation.
// List files explicitly and supply directories only for names chosen by the tool.
// A destination missing from this snapshot must still be absent when published.
func PrepareOutputs(ctx context.Context, files []string, dirs ...string) (context.Context, error) {
	p := &preparedOutputs{before: make(map[string]fs.FileInfo), entries: make(map[string]fs.FileInfo), requested: map[string]string{}}
	for _, path := range files {
		if path == "" {
			continue
		}
		entry, err := entryPath(path)
		if err != nil {
			return ctx, err
		}
		info, err := os.Lstat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ctx, err
		}
		p.entries[entry] = info
		resolved, err := destinationPath(path)
		if err != nil {
			return ctx, err
		}
		p.requested[path] = resolved
		info, err = os.Stat(resolved)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ctx, err
		}
		p.before[resolved] = info
	}
	for _, dir := range dirs {
		// The final component may not exist. Keep the filesystem meaning of symlink/..
		// while removing the separator that would make Split treat it as its own parent.
		if trimmed := strings.TrimRight(dir, "/"); trimmed != "" {
			dir = trimmed
		}
		resolved, err := destinationPath(dir)
		if err != nil {
			return ctx, err
		}
		p.requested[dir] = resolved
		listing, err := OutputEntries(resolved)
		if err != nil {
			return ctx, err
		}
		if listing != nil {
			maps.Copy(p.before, listing.files)
		}
	}
	return context.WithValue(ctx, outputKey{}, p), nil
}

// Resolve the parent before cleaning "..". The final entry may not yet exist.
func entryPath(path string) (string, error) {
	dir, base := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(parent, base))
}

// A dangling final link still selects a destination. Follow it before comparing paths.
func destinationPath(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode()&os.ModeSymlink == 0 {
			return entryPath(path)
		}
		if err != nil {
			return "", err
		}
		target, err := os.Readlink(path)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		path = target
	}
	return "", fs.ErrInvalid
}

// CheckPreparedOutputs verifies request paths and cancellation before a directory move.
// PublishStaged performs these checks itself for files.
func CheckPreparedOutputs(ctx context.Context) error {
	p, _ := ctx.Value(outputKey{}).(*preparedOutputs)
	if err := p.checkRequests(); err != nil {
		return err
	}
	return ctx.Err()
}

func (p *preparedOutputs) checkRequests() error {
	if p == nil {
		return nil
	}
	for raw, expected := range p.requested {
		current, err := destinationPath(raw)
		if err != nil || current != expected {
			return &os.PathError{Op: "publish", Path: raw, Err: ErrOutputChanged}
		}
	}
	return nil
}

func (p *preparedOutputs) check(f StagedFile, path string) error {
	if p == nil {
		return nil
	}
	old := findObserved(p.before, path)
	if f.Remove {
		old = findObserved(p.entries, path)
	}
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

// WatchOutput snapshots one destination before the first probe. Run the returned check
// before accepting the current file for replacement, even when the caller gave --force.
func WatchOutput(path string) func() error {
	before, err := os.Lstat(path)
	return func() error {
		// Leave directory operands to the provider's output-name validation.
		if strings.HasSuffix(path, "/") {
			return nil
		}
		now, statErr := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) && errors.Is(statErr, fs.ErrNotExist) {
			return nil
		}
		if err == nil && statErr == nil && Unchanged(before, now) {
			return nil
		}
		return &os.PathError{Op: "replace", Path: path, Err: ErrOutputChanged}
	}
}
