package client

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

// ValidateOutputFile checks that path names a writable file inside an existing directory.
func ValidateOutputFile(path, field string) error {
	_, _, err := resolveOutputTarget(path, field)
	return err
}

// ValidateDistinctPaths forbids identical resolved source and destination paths.
func ValidateDistinctPaths(input, output, field string) error {
	if input == "" || output == "" {
		return nil
	}
	inPath, err := filepath.Abs(input)
	if err != nil {
		return nil
	}
	outPath, err := filepath.Abs(output)
	if err != nil {
		return nil
	}
	if resolvedIn, err := filepath.EvalSymlinks(inPath); err == nil {
		inPath = resolvedIn
	}
	if resolvedOut, err := resolveDestination(outPath); err == nil {
		outPath = resolvedOut
		if dir, base := filepath.Split(outPath); dir != "" {
			if realDir, err := filepath.EvalSymlinks(dir); err == nil {
				outPath = filepath.Join(realDir, base)
			}
		}
	}
	if inPath == outPath {
		return &UsageError{Name: field, HintKey: "same_path", Reason: "input and output resolve to the same file"}
	}
	inInfo, inErr := os.Stat(inPath)
	outInfo, outErr := os.Stat(outPath)
	if inErr == nil && outErr == nil && os.SameFile(inInfo, outInfo) {
		return &UsageError{Name: field, HintKey: "same_path", Reason: "input and output refer to the same file"}
	}
	return nil
}

type stagedOutput struct {
	path  string
	dest  string
	mode  os.FileMode
	moved bool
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
	return &stagedOutput{path: name, dest: resolved, mode: mode}, nil
}

func (s *stagedOutput) cleanup() {
	if !s.moved {
		_ = os.Remove(s.path)
	}
}

func (s *stagedOutput) publish() (int64, error) {
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, &EncodeFailedError{Reason: "handbrake produced no output file"}
	}
	if err := os.Chmod(s.path, s.mode); err != nil {
		return 0, &RuntimeError{Reason: "could not set handbrake output permissions"}
	}
	if err := os.Rename(s.path, s.dest); err != nil {
		return 0, &RuntimeError{Reason: "could not publish handbrake output"}
	}
	s.moved = true
	return info.Size(), nil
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

func resolveOutputTarget(path, field string) (string, os.FileInfo, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "output must be a regular local file"}
	if path == "" || path == "-" {
		return "", nil, invalidFile
	}
	if strings.IndexByte(path, 0) >= 0 {
		return "", nil, &UsageError{Name: field, HintKey: "nul", Reason: field + " contains a NUL byte"}
	}
	invalidDir := &UsageError{Name: field, HintKey: "output_directory", Reason: "output needs an existing parent directory"}
	resolved, err := resolveDestination(path)
	if err != nil {
		return "", nil, invalidDir
	}
	dir, base := filepath.Split(resolved)
	if base == "" {
		return "", nil, invalidFile
	}
	if dir == "" {
		dir = "."
	}
	parent, err := os.Stat(dir)
	if err != nil || !parent.IsDir() {
		return "", nil, invalidDir
	}
	info, err := os.Stat(resolved)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, invalidDir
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
			target = filepath.Join(dir, target)
		}
		path = target
	}
	return "", errors.New("too many output symlinks")
}
