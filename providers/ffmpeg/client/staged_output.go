package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

type stagedOutput struct {
	before   os.FileInfo
	stageDir string
	path     string
	dest     string
	mode     os.FileMode
	moved    bool
}

// stageOutput creates a private staging directory beside dest preserving its extension.
func stageOutput(dest string) (*stagedOutput, error) {
	return stagePath(dest, "output")
}

// stagePath creates a private staging directory beside dest for a single staged file.
func stagePath(dest, field string) (*stagedOutput, error) {
	resolved, info, err := resolveOutputTarget(dest, field)
	if err != nil {
		return nil, err
	}
	dir, base := filepath.Split(resolved)
	if dir == "" {
		dir = "."
	}
	stageDir, err := os.MkdirTemp(dir, ".ncly-ffmpeg-stage-*")
	if err != nil {
		return nil, &RuntimeError{Reason: "could not create ffmpeg staging directory"}
	}
	path := filepath.Join(stageDir, "out"+filepath.Ext(base))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, &RuntimeError{Reason: "could not stage ffmpeg output"}
	}
	staged := &stagedOutput{before: info, stageDir: stageDir, path: path, dest: resolved}
	if info == nil {
		info, err = f.Stat()
		if err != nil {
			_ = f.Close()
			staged.cleanup()
			return nil, &RuntimeError{Reason: "could not inspect staged ffmpeg output"}
		}
	}
	staged.mode = info.Mode().Perm()
	if info.Mode().Perm()&0o200 == 0 {
		_ = f.Chmod(info.Mode().Perm() | 0o200)
	}
	if err := f.Close(); err != nil {
		staged.cleanup()
		return nil, &RuntimeError{Reason: "could not prepare staged ffmpeg output"}
	}
	return staged, nil
}

func resolveOutputTarget(path, field string) (string, os.FileInfo, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "ffmpeg output must be a regular local file"}
	if path == "" || path == "-" {
		return "", nil, invalidFile
	}
	invalidPath := &UsageError{Name: field, HintKey: "output_directory", Reason: "ffmpeg output needs an existing parent directory"}
	resolved, err := resolveDestination(path)
	if err != nil {
		return "", nil, invalidPath
	}
	dir, base := filepath.Split(resolved)
	if base == "" {
		return "", nil, invalidFile
	}
	if dir == "" {
		dir = "."
	}
	if parent, err := os.Stat(dir); err != nil || !parent.IsDir() {
		return "", nil, invalidPath
	}
	info, err := os.Stat(resolved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, invalidPath
	}
	if info != nil && !info.Mode().IsRegular() {
		return "", nil, invalidFile
	}
	return resolved, info, nil
}

func resolveDestination(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return resolveMissingParent(path), nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if resolved, evalErr := filepath.EvalSymlinks(path); evalErr == nil {
				return resolved, nil
			}
			return path, nil
		}
		resolved, err := filepath.EvalSymlinks(path)
		if !errors.Is(err, os.ErrNotExist) {
			return resolved, err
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
	return "", errors.New("too many ffmpeg output symlinks")
}

func resolveMissingParent(path string) string {
	dir, base := filepath.Split(path)
	if base == "" {
		return path
	}
	lookup := dir
	if lookup == "" {
		lookup = "."
	}
	realDir, err := filepath.EvalSymlinks(lookup)
	if err != nil {
		return path
	}
	return filepath.Join(realDir, base)
}

func (s *stagedOutput) cleanup() {
	if s == nil {
		return
	}
	if s.stageDir != "" {
		_ = os.RemoveAll(s.stageDir)
	}
}

func (s *stagedOutput) publish(ctx context.Context) error {
	return publishSet(ctx, nil, s)
}

func publishSet(ctx context.Context, files []platform.StagedFile, outputs ...*stagedOutput) error {
	for _, s := range outputs {
		if s == nil {
			continue
		}
		entries, err := platform.StageEntries(s.stageDir)
		if err != nil {
			return &RuntimeError{Reason: "could not inspect ffmpeg staging directory"}
		}
		want := filepath.Base(s.path)
		if len(entries) != 1 || entries[0].Name() != want {
			return &RuntimeError{Reason: "ffmpeg produced unexpected auxiliary files in staging directory"}
		}
		if err := os.Chmod(s.path, s.mode); err != nil {
			return &RuntimeError{Reason: "could not set ffmpeg output permissions"}
		}
		files = append(files, platform.StagedFile{Stage: s.path, Path: s.dest, Before: s.before})
	}
	if err := platform.PublishStaged(ctx, files...); err != nil {
		return err
	}
	for _, s := range outputs {
		if s != nil {
			s.moved = true
			platform.CleanupStage(ctx, s.stageDir)
		}
	}
	return nil
}
