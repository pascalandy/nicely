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

// stageOutput creates a temp file beside dest preserving its file extension.
func stageOutput(dest string) (*stagedOutput, error) {
	resolved, info, err := resolveOutputTarget(dest, "output")
	if err != nil {
		return nil, err
	}
	dir, base := filepath.Split(resolved)
	ext := filepath.Ext(base)
	f, err := openStagedFile(dir, ext)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage ffmpeg output"}
	}
	staged := &stagedOutput{file: f, dest: resolved}
	if info == nil {
		info, err = f.Stat()
		if err != nil {
			staged.cleanup()
			return nil, &RuntimeError{Reason: "could not inspect staged ffmpeg output"}
		}
	}
	staged.mode = info.Mode().Perm()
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
	return "", errors.New("too many ffmpeg output symlinks")
}

func openStagedFile(dir, ext string) (*os.File, error) {
	for range 10 {
		path := dir + ".ncly-ffmpeg-" + rand.Text() + ext
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
		if !errors.Is(err, os.ErrExist) {
			return file, err
		}
	}
	return nil, errors.New("could not allocate a unique staged path")
}

func (s *stagedOutput) closeForFFmpeg() error {
	var err error
	if info, statErr := s.file.Stat(); statErr != nil {
		err = statErr
	} else if info.Mode().Perm()&0o200 == 0 {
		err = s.file.Chmod(info.Mode().Perm() | 0o200)
	}
	closeErr := s.file.Close()
	if err != nil || closeErr != nil {
		return &RuntimeError{Reason: "could not prepare staged ffmpeg output"}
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
		return &RuntimeError{Reason: "could not set ffmpeg output permissions"}
	}
	if err := os.Rename(s.file.Name(), s.dest); err != nil {
		return &RuntimeError{Reason: "could not install ffmpeg output"}
	}
	s.moved = true
	return nil
}
