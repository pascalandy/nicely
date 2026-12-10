package client

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

type stagedOutput struct {
	file  *os.File
	dest  string
	mode  os.FileMode
	moved bool
}

func stageOutput(dest string) (*stagedOutput, error) {
	resolved, err := resolveDestination(dest)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not resolve qpdf output"}
	}
	info, err := os.Stat(resolved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, &RuntimeError{Reason: "could not inspect qpdf output"}
	}
	if info != nil && !info.Mode().IsRegular() {
		return nil, &RuntimeError{Reason: "qpdf output target is not a regular file"}
	}
	dir, _ := filepath.Split(resolved)
	f, err := openStagedFile(dir)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage qpdf output"}
	}
	staged := &stagedOutput{file: f, dest: resolved}
	if info == nil {
		info, err = f.Stat()
		if err != nil {
			staged.cleanup()
			return nil, &RuntimeError{Reason: "could not inspect staged qpdf output"}
		}
	}
	staged.mode = info.Mode().Perm()
	return staged, nil
}

func resolveDestination(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return path, nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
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
	return "", errors.New("too many qpdf output symlinks")
}

func openStagedFile(dir string) (*os.File, error) {
	for range 10 {
		path := dir + ".ncly-qpdf-" + rand.Text()
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
		if !errors.Is(err, os.ErrExist) {
			return file, err
		}
	}
	return nil, errors.New("could not allocate a unique staged path")
}

func (s *stagedOutput) closeForQPDF() error {
	info, err := s.file.Stat()
	if err == nil && info.Mode().Perm()&0o200 == 0 {
		err = s.file.Chmod(info.Mode().Perm() | 0o200)
	}
	closeErr := s.file.Close()
	if err != nil || closeErr != nil {
		return &RuntimeError{Reason: "could not prepare staged qpdf output"}
	}
	return nil
}

func (s *stagedOutput) cleanup() {
	_ = s.file.Close()
	if !s.moved {
		_ = os.Remove(s.file.Name())
	}
}

func (s *stagedOutput) publish() error {
	if err := os.Chmod(s.file.Name(), s.mode); err != nil {
		return &RuntimeError{Reason: "could not set qpdf output permissions"}
	}
	if err := os.Rename(s.file.Name(), s.dest); err != nil {
		return &RuntimeError{Reason: "could not install qpdf output"}
	}
	s.moved = true
	return nil
}

func (s *stagedOutput) writeAtomicBytes(data []byte) error {
	if _, err := s.file.Write(data); err != nil {
		return &RuntimeError{Reason: "could not write qpdf output"}
	}
	if err := s.file.Sync(); err != nil {
		return &RuntimeError{Reason: "could not sync qpdf output"}
	}
	if err := s.file.Close(); err != nil {
		return &RuntimeError{Reason: "could not close qpdf output"}
	}
	return s.publish()
}
