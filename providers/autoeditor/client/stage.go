package client

import (
	"os"
	"path/filepath"
)

type stagedDir struct {
	dir    string
	target ResolvedTarget
}

func newStagedDir(target ResolvedTarget) (*stagedDir, error) {
	dir, err := os.MkdirTemp(target.Dir, ".ncly-autoeditor-*")
	if err != nil {
		return nil, &RuntimeError{Reason: "could not create staging directory"}
	}
	return &stagedDir{dir: dir, target: target}, nil
}

func (s *stagedDir) cleanup() {
	_ = os.RemoveAll(s.dir)
}

func (s *stagedDir) path(name string) string {
	return joinDirBase(s.dir, name)
}

func (s *stagedDir) publishFile(stagedPath string, destTarget ResolvedTarget) error {
	mode, err := desiredMode(destTarget.Info, s.dir)
	if err != nil {
		return err
	}
	if err := os.Chmod(stagedPath, mode); err != nil {
		return &RuntimeError{Reason: "could not set output file permissions"}
	}
	if err := os.Rename(stagedPath, destTarget.Resolved); err != nil {
		return &RuntimeError{Reason: "could not publish staged output"}
	}
	return nil
}

type stagedOutput struct {
	src    string
	path   string
	target ResolvedTarget
}

func (s *stagedDir) resolveSidecarOutputs(stageStem string, exts []string, reserved ...ResolvedTarget) ([]stagedOutput, error) {
	if len(exts) == 0 {
		return nil, nil
	}
	destExt := filepath.Ext(s.target.Base)
	destStem := s.target.Base[:len(s.target.Base)-len(destExt)]
	var planned []stagedOutput
	for _, subExt := range exts {
		src := s.path(stageStem + subExt)
		if info, err := os.Stat(src); err != nil || !info.Mode().IsRegular() {
			continue
		}
		destPath := joinDirBase(s.target.Dir, destStem+subExt)
		destTarget, err := ResolveOutputTarget(destPath, "output")
		if err != nil {
			return nil, err
		}
		if targetsAlias(destTarget, s.target) {
			return nil, outputCollisionError("sidecar path aliases output destination")
		}
		for _, res := range reserved {
			if targetsAlias(destTarget, res) {
				return nil, outputCollisionError("sidecar path aliases another output destination")
			}
		}
		for _, prev := range planned {
			if targetsAlias(destTarget, prev.target) {
				return nil, outputCollisionError("sidecar paths alias the same destination")
			}
		}
		planned = append(planned, stagedOutput{src: src, path: destPath, target: destTarget})
	}
	return planned, nil
}

func (s *stagedDir) publishOutputs(planned []stagedOutput) ([]string, error) {
	if len(planned) == 0 {
		return nil, nil
	}
	published := make([]string, 0, len(planned))
	for _, item := range planned {
		if err := s.publishFile(item.src, item.target); err != nil {
			return nil, err
		}
		published = append(published, item.path)
	}
	return published, nil
}

func (s *stagedDir) resolveClipOutputs(input string, clipNames []string) ([]stagedOutput, []ResolvedTarget, error) {
	planned := make([]stagedOutput, 0, len(clipNames))
	targets := make([]ResolvedTarget, 0, len(clipNames))
	for _, name := range clipNames {
		destPath := joinDirBase(s.target.Dir, name)
		destTarget, err := ResolveOutputTarget(destPath, "output")
		if err != nil {
			return nil, nil, err
		}
		if err := ValidateDistinctFromTarget(input, destTarget, "output"); err != nil {
			return nil, nil, err
		}
		if targetsAlias(destTarget, s.target) {
			return nil, nil, outputCollisionError("numbered clip path aliases output destination")
		}
		for _, prev := range targets {
			if targetsAlias(destTarget, prev) {
				return nil, nil, outputCollisionError("numbered clip paths alias the same destination")
			}
		}
		planned = append(planned, stagedOutput{src: s.path(name), path: destPath, target: destTarget})
		targets = append(targets, destTarget)
	}
	return planned, targets, nil
}

func desiredMode(existing os.FileInfo, stageDir string) (os.FileMode, error) {
	if existing != nil {
		return existing.Mode().Perm(), nil
	}
	probe := joinDirBase(stageDir, ".umask-probe")
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		return 0o644, nil
	}
	info, statErr := f.Stat()
	_ = f.Close()
	_ = os.Remove(probe)
	if statErr != nil {
		return 0o644, nil
	}
	return info.Mode().Perm(), nil
}
