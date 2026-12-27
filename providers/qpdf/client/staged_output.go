package client

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
)

type stagedOutput struct {
	before os.FileInfo
	file   *os.File
	dest   string
	mode   os.FileMode
	moved  bool
}

func stageOutput(dest string) (*stagedOutput, error) {
	resolved, info, err := resolveOutputTarget(dest, "output")
	if err != nil {
		return nil, err
	}
	dir, _ := filepath.Split(resolved)
	f, err := openStagedFile(dir)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage qpdf output"}
	}
	staged := &stagedOutput{before: info, file: f, dest: resolved}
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

func resolveOutputTarget(path, field string) (string, os.FileInfo, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "qpdf output must be a regular local file"}
	if path == "-" {
		return "", nil, invalidFile
	}
	invalidPath := &UsageError{Name: field, HintKey: "output_directory", Reason: "qpdf output needs a resolvable parent directory"}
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

func (s *stagedOutput) closeForQPDF(private bool) error {
	var err error
	if private {
		err = s.file.Chmod(0o600)
	} else if info, statErr := s.file.Stat(); statErr != nil {
		err = statErr
	} else if info.Mode().Perm()&0o200 == 0 {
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

func (s *stagedOutput) publish(ctx context.Context, opts writeOptions) error {
	pass1 := opts.pass1
	var files []platform.StagedFile
	for _, out := range []*stagedOutput{s, pass1} {
		if out == nil {
			continue
		}
		if err := os.Chmod(out.file.Name(), out.mode); err != nil {
			return &RuntimeError{Reason: "could not set qpdf output permissions"}
		}
		files = append(files, platform.StagedFile{Stage: out.file.Name(), Path: out.dest, Before: out.before})
	}
	if opts.streams != nil {
		files = append(files, opts.streams.files...)
	}
	if err := platform.PublishStaged(ctx, files...); err != nil {
		return err
	}
	s.moved = true
	if pass1 != nil {
		pass1.moved = true
	}
	return nil
}

func (s *stagedOutput) writeAtomicBytes(ctx context.Context, data []byte) error {
	if _, err := s.file.Write(data); err != nil {
		return &RuntimeError{Reason: "could not write qpdf output"}
	}
	if err := s.file.Sync(); err != nil {
		return &RuntimeError{Reason: "could not sync qpdf output"}
	}
	if err := s.file.Close(); err != nil {
		return &RuntimeError{Reason: "could not close qpdf output"}
	}
	return s.publish(ctx, writeOptions{})
}
