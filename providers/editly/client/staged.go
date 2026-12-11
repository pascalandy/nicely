package client

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

type stagedOutput struct {
	path  string
	dest  string
	mode  os.FileMode
	moved bool
}

func stageOutput(target OutputTarget) (*stagedOutput, error) {
	dir, _ := filepath.Split(target.Resolved)
	file, err := openStagedFile(dir, target.Ext)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage editly output"}
	}
	path := file.Name()
	mode := os.FileMode(0o644)
	if target.ExistingInfo != nil {
		mode = target.ExistingInfo.Mode().Perm()
	} else if info, statErr := file.Stat(); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return nil, &RuntimeError{Reason: "could not prepare staged editly output"}
	}
	return &stagedOutput{path: path, dest: target.Resolved, mode: mode}, nil
}

func openStagedFile(dir, ext string) (*os.File, error) {
	for range 10 {
		path := dir + ".ncly-editly-" + rand.Text() + ext
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
		if !errors.Is(err, os.ErrExist) {
			return file, err
		}
	}
	return nil, errors.New("could not allocate a unique staged path")
}

func (s *stagedOutput) cleanup() {
	if !s.moved {
		_ = os.Remove(s.path)
	}
}

func (s *stagedOutput) publish() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, &RuntimeError{Reason: "editly did not produce an output file"}
	}
	if err := os.Chmod(s.path, s.mode); err != nil {
		return 0, &RuntimeError{Reason: "could not set editly output permissions"}
	}
	if err := os.Rename(s.path, s.dest); err != nil {
		return 0, &RuntimeError{Reason: "could not publish editly output"}
	}
	s.moved = true
	return info.Size(), nil
}
