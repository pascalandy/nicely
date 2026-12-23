package client

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"
)

type CacheClearRequest struct {
	CacheDir string
	Config   string
}

type CachePlan struct {
	ConfigPath    string
	ConfigExists  bool
	CacheDir      string
	ExistingFiles []string
}

type CacheClearResult struct {
	CacheDir       string
	Cleared        bool
	RemovedFiles   []string
	RemovedCount   int
	ConfigWarnings []string
}

// PrepareCacheClear validates inputs and lists existing cache files without writing.
func PrepareCacheClear(req CacheClearRequest) (CachePlan, error) {
	cfg, err := LoadEffectiveConfig(req.Config)
	if err != nil {
		return CachePlan{}, err
	}
	dir := req.CacheDir
	if dir != "" {
		dir, err = expandHomePath(dir)
		if err != nil {
			return CachePlan{}, &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: err.Error()}
		}
	} else {
		dir = cfg.CacheDir
	}
	if dir == "" {
		dir, err = DefaultCacheDir()
		if err != nil {
			return CachePlan{}, &RuntimeError{MsgKey: "runtime_default_cache_dir", Reason: "cannot determine default cache directory"}
		}
	}
	resolved, err := ValidateCacheDir(dir)
	if err != nil {
		return CachePlan{}, err
	}
	existing, err := listCacheFiles(resolved)
	if err != nil {
		return CachePlan{}, err
	}
	protected := make([]string, 0, len(existing)+2)
	if cfg.Path != "" {
		protected = append(protected, cfg.Path)
	}
	protected = append(protected, resolved+string(os.PathSeparator)+"subliminal.dbm")
	protected = append(protected, existing...)
	if err := ValidateLogfile(cfg.Logfile, protected); err != nil {
		return CachePlan{}, err
	}
	return CachePlan{ConfigPath: cfg.Path, ConfigExists: cfg.Exists, CacheDir: resolved, ExistingFiles: existing}, nil
}

// ClearCache runs subliminal cache --clear-subliminal and removes leftover DBM files.
func (c *Client) ClearCache(ctx context.Context, req CacheClearRequest) (CacheClearResult, error) {
	plan, err := PrepareCacheClear(req)
	if err != nil {
		return CacheClearResult{}, err
	}
	if len(plan.ExistingFiles) == 0 && !plan.ConfigExists {
		return CacheClearResult{
			CacheDir:     plan.CacheDir,
			Cleared:      false,
			RemovedFiles: []string{},
		}, nil
	}
	args := make([]string, 0, 8)
	if plan.ConfigPath != "" {
		args = append(args, "--config", plan.ConfigPath)
	}
	args = append(args, "--logfile", "", "--cache-dir", plan.CacheDir, "cache", "--clear-subliminal")
	raw, warnings, err := c.invoke(ctx, args, 30*time.Second, plan.CacheDir)
	if err != nil {
		return CacheClearResult{}, err
	}
	if err := ParseCacheClearOutput(raw.stdout); err != nil {
		return CacheClearResult{}, err
	}
	if err := removeRemainingCacheFiles(plan.CacheDir); err != nil {
		return CacheClearResult{}, err
	}
	remaining, err := listCacheFiles(plan.CacheDir)
	if err != nil || len(remaining) > 0 {
		return CacheClearResult{}, &RuntimeError{MsgKey: "runtime_cache_remains", Reason: "subliminal cache files remain after clear"}
	}
	removed := plan.ExistingFiles
	if removed == nil {
		removed = []string{}
	}
	return CacheClearResult{
		CacheDir:       plan.CacheDir,
		Cleared:        len(removed) > 0,
		RemovedFiles:   removed,
		RemovedCount:   len(removed),
		ConfigWarnings: warnings,
	}, nil
}

func listCacheFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cannot read cache directory"}
	}
	files := []string{}
	for _, entry := range entries {
		if !isCacheFileName(entry.Name()) {
			continue
		}
		full := dir + string(os.PathSeparator) + entry.Name()
		info, lErr := os.Lstat(full)
		if lErr != nil {
			return nil, &RuntimeError{MsgKey: "runtime_cache_inspect", Reason: "cannot inspect cache file"}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, &UsageError{Name: "cache-dir", HintKey: "cache_symlink", Reason: "cache file must not be a symlink"}
		}
		files = append(files, full)
	}
	slices.Sort(files)
	return files, nil
}

// removeRemainingCacheFiles absorbs subliminal 2.8.0's cache --clear-subliminal bug (cli.py:234).
func removeRemainingCacheFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &RuntimeError{MsgKey: "runtime_cache_read_after", Reason: "cannot read cache directory after clear"}
	}
	for _, entry := range entries {
		if !isCacheFileName(entry.Name()) {
			continue
		}
		full := dir + string(os.PathSeparator) + entry.Name()
		info, lErr := os.Lstat(full)
		if lErr != nil {
			return &RuntimeError{MsgKey: "runtime_cache_leftover_inspect", Reason: "cannot inspect leftover cache file"}
		}
		if info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return &RuntimeError{MsgKey: "runtime_cache_non_regular", Reason: "refusing to remove non-regular cache entry"}
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
			return &RuntimeError{MsgKey: "runtime_cache_remove", Reason: "could not remove leftover cache file"}
		}
	}
	return nil
}
