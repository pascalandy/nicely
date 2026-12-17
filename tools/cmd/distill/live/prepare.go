package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/tools/cmd/distill/workspace"
)

func prepare(ctx context.Context, w *workspace.Workspace, b Binding, p Plan, stage string) error {
	if err := snapshot(ctx, b.Repository, stage, b.Tool, p.Build); err != nil {
		return err
	}
	build := p.Build
	build.Source = stage
	build.Sidecars = map[string][]byte{}
	provider := filepath.Join(stage, "providers", b.Tool)
	manifest, err := os.ReadFile(filepath.Join(provider, "manifest.toml"))
	if err != nil {
		return err
	}
	build.Sidecars[build.Name+".toml"] = manifest
	for _, kind := range []string{"locales", "skill"} {
		base := filepath.Join(provider, kind)
		if err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			build.Sidecars[build.Name+"."+kind+"/"+filepath.ToSlash(rel)] = data
			return nil
		}); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(filepath.Join(stage, "vendor")); errors.Is(err, fs.ErrNotExist) {
		// Local replacements could escape the pinned snapshot, so this runner does not support them.
		edit := exec.CommandContext(ctx, p.Go, "mod", "edit", "-json")
		edit.Dir, edit.Env = stage, w.Environment()
		data, err := edit.Output()
		if err != nil {
			return fmt.Errorf("read pinned go.mod: %w", err)
		}
		var module struct {
			Replace []struct{ New struct{ Version string } }
		}
		if err := json.Unmarshal(data, &module); err != nil {
			return fmt.Errorf("read pinned module replacements: %w", err)
		}
		for _, r := range module.Replace {
			if r.New.Version == "" {
				return fmt.Errorf("unsupported local dependency replacement")
			}
		}
		// Regenerate dependencies from pinned module files, using only the verified local module cache.
		cmd := exec.CommandContext(ctx, p.Go, "env", "GOMODCACHE")
		cache, err := cmd.Output()
		if err != nil {
			return err
		}
		before := map[string]string{}
		for _, name := range []string{"go.mod", "go.sum"} {
			before[name], err = fileHash(filepath.Join(stage, name))
			if err != nil {
				return err
			}
		}
		for _, args := range [][]string{{"mod", "verify"}, {"mod", "vendor"}} {
			cmd = exec.CommandContext(ctx, p.Go, args...)
			cmd.Dir, cmd.Env = stage, append(w.Environment(), "GOMODCACHE="+strings.TrimSpace(string(cache)), "GOSUMDB=off")
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("offline dependencies: %w", err)
			}
		}
		for name, want := range before {
			got, err := fileHash(filepath.Join(stage, name))
			if err != nil || got != want {
				return fmt.Errorf("vendoring changed pinned module inputs")
			}
		}
	} else if err != nil {
		return err
	}
	// Tracked vendor bytes are part of the pinned snapshot; caller-prepared vendor bytes never enter this build.
	if err := w.Build(ctx, build); err != nil {
		return err
	}
	current, err := sourceRevision(ctx, b.Repository)
	if err != nil || current != build.Revision {
		return fmt.Errorf("source HEAD changed during build")
	}
	return nil
}
