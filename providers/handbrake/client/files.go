package client

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// ValidateInputSource checks that a media source file or disc directory exists.
func ValidateInputSource(path, field string) error {
	if path == "" {
		return &UsageError{Name: field, HintKey: "required", Reason: field + " is required"}
	}
	if strings.IndexByte(path, 0) >= 0 {
		return &UsageError{Name: field, HintKey: "nul", Reason: field + " contains a NUL byte"}
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &FileNotFoundError{Path: path, Reason: "input does not exist"}
		}
		return &UsageError{Name: field, HintKey: "input_source", Reason: "input is not accessible"}
	}
	if !info.Mode().IsRegular() && !info.IsDir() {
		return &UsageError{Name: field, HintKey: "input_source", Reason: "input must be a file or directory"}
	}
	return nil
}

// ValidateRegularFile checks that path points to an existing regular file.
func ValidateRegularFile(path, field string) error {
	if path == "" {
		return &UsageError{Name: field, HintKey: "required", Reason: field + " is required"}
	}
	if strings.IndexByte(path, 0) >= 0 {
		return &UsageError{Name: field, HintKey: "nul", Reason: field + " contains a NUL byte"}
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &FileNotFoundError{Path: path, Reason: "file does not exist"}
		}
		return &UsageError{Name: field, HintKey: "regular", Reason: "file is not readable"}
	}
	if !info.Mode().IsRegular() {
		return &UsageError{Name: field, HintKey: "regular", Reason: "path is not a regular file"}
	}
	return nil
}

type stagedOutput struct {
	before os.FileInfo
	path   string
	dest   string
	mode   os.FileMode
	moved  bool
}

func stageOutput(dest string) (*stagedOutput, error) {
	resolved, info, err := resolveOutputTarget(dest, "output")
	if err != nil {
		return nil, err
	}
	dir, base := filepath.Split(resolved)
	if dir == "" {
		dir = "."
	}
	ext := filepath.Ext(base)
	f, err := openStagedFile(dir, ext)
	if err != nil {
		return nil, &RuntimeError{Reason: "could not stage handbrake output"}
	}
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	} else if st, statErr := f.Stat(); statErr == nil {
		mode = st.Mode().Perm()
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return nil, &RuntimeError{Reason: "could not prepare staged handbrake output"}
	}
	return &stagedOutput{before: info, path: name, dest: resolved, mode: mode}, nil
}

func (s *stagedOutput) cleanup() {
	if !s.moved {
		_ = os.Remove(s.path)
	}
}

func (s *stagedOutput) preparePublish() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, &EncodeFailedError{Reason: "handbrake produced no output file"}
	}
	if err := os.Chmod(s.path, s.mode); err != nil {
		return 0, &RuntimeError{Reason: "could not set handbrake output permissions"}
	}
	return info.Size(), nil
}

func (s *stagedOutput) publish(ctx context.Context, allowOverwrite bool) (int64, error) {
	size, err := s.preparePublish()
	if err != nil {
		return 0, err
	}
	f := platform.StagedFile{Stage: s.path, Path: s.dest}
	if allowOverwrite {
		f.Before = s.before
	}
	if err := platform.PublishStaged(ctx, f); err != nil {
		return 0, publishError(err, allowOverwrite)
	}
	s.moved = true
	return size, nil
}

func publishError(err error, allowOverwrite bool) error {
	var pathErr *os.PathError
	if !allowOverwrite && errors.Is(err, os.ErrExist) && errors.As(err, &pathErr) {
		return errors.Join(&ConfirmationRequiredError{Path: pathErr.Path, Reason: "destination appeared before publish"}, err)
	}
	return errors.Join(&RuntimeError{Reason: "could not publish handbrake output"}, err)
}

func publishAll(ctx context.Context, outputs []*stagedOutput, allowOverwrite bool) error {
	files := make([]platform.StagedFile, 0, len(outputs))
	for _, s := range outputs {
		if _, err := s.preparePublish(); err != nil {
			return err
		}
		f := platform.StagedFile{Stage: s.path, Path: s.dest}
		if allowOverwrite {
			f.Before = s.before
		}
		files = append(files, f)
	}
	if err := platform.PublishStaged(ctx, files...); err != nil {
		return publishError(err, allowOverwrite)
	}
	for _, s := range outputs {
		s.moved = true
	}
	return nil
}

func openStagedFile(dir, ext string) (*os.File, error) {
	for range 10 {
		path := filepath.Join(dir, ".ncly-handbrake-"+rand.Text()+ext)
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
		if !errors.Is(err, os.ErrExist) {
			return file, err
		}
	}
	return nil, errors.New("could not allocate a unique staged path")
}
