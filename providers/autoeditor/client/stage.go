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

func (s *stagedDir) publishSidecars(stageStem string, exts []string) ([]string, error) {
	if len(exts) == 0 {
		return nil, nil
	}
	destExt := filepath.Ext(s.target.Base)
	destStem := s.target.Base[:len(s.target.Base)-len(destExt)]
	var published []string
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
		if err := s.publishFile(src, destTarget); err != nil {
			return nil, err
		}
		published = append(published, destPath)
	}
	return published, nil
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
