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
	inPath := canonicalPath(input)
	outPath := canonicalPath(output)
	if inPath != "" && outPath != "" && inPath == outPath {
		return &UsageError{Name: field, HintKey: "same_path", Reason: "input and output resolve to the same file"}
	}
	inInfo, inErr := os.Stat(inPath)
	outInfo, outErr := os.Stat(outPath)
	if inErr == nil && outErr == nil && os.SameFile(inInfo, outInfo) {
		return &UsageError{Name: field, HintKey: "same_path", Reason: "input and output refer to the same file"}
	}
	return nil
}

func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved
	}
	if resolved, err := resolveDestination(abs); err == nil {
		abs = resolved
	}
	if dir, base := filepath.Split(abs); dir != "" && base != "" {
		if realDir, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(realDir, base)
		}
	}
	return abs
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

func (s *stagedOutput) publish(allowOverwrite bool) (int64, error) {
	size, err := s.preparePublish()
	if err != nil {
		return 0, err
	}
	if allowOverwrite {
		if err := os.Rename(s.path, s.dest); err != nil {
			return 0, &RuntimeError{Reason: "could not publish handbrake output"}
		}
		s.moved = true
		return size, nil
	}
	// os.Link fails atomically with os.ErrExist when a destination appeared after check time.
	if err := os.Link(s.path, s.dest); err != nil {
		if errors.Is(err, os.ErrExist) {
			return 0, &ConfirmationRequiredError{Path: s.dest, Reason: "destination appeared before publish"}
		}
		if _, statErr := os.Lstat(s.dest); statErr == nil {
			return 0, &ConfirmationRequiredError{Path: s.dest, Reason: "destination appeared before publish"}
		}
		return 0, &RuntimeError{Reason: "could not publish handbrake output"}
	}
	s.moved = true
	_ = os.Remove(s.path)
	return size, nil
}

type publishRecord struct {
	staged   *stagedOutput
	backup   string
	backedUp bool
	moved    bool
}

func publishAll(outputs []*stagedOutput, allowOverwrite bool) error {
	for _, s := range outputs {
		if _, err := s.preparePublish(); err != nil {
			return err
		}
	}
	if allowOverwrite {
		return publishAllOverwrite(outputs)
	}
	linked := make([]string, 0, len(outputs))
	for _, s := range outputs {
		if err := os.Link(s.path, s.dest); err != nil {
			for _, p := range linked {
				_ = os.Remove(p)
			}
			if errors.Is(err, os.ErrExist) {
				return &ConfirmationRequiredError{Path: s.dest, Reason: "destination appeared before publish"}
			}
			if _, statErr := os.Lstat(s.dest); statErr == nil {
				return &ConfirmationRequiredError{Path: s.dest, Reason: "destination appeared before publish"}
			}
			return &RuntimeError{Reason: "could not publish handbrake output"}
		}
		linked = append(linked, s.dest)
	}
	for _, s := range outputs {
		s.moved = true
		_ = os.Remove(s.path)
	}
	return nil
}

func publishAllOverwrite(outputs []*stagedOutput) error {
	records := make([]publishRecord, 0, len(outputs))
	rollback := func() {
		for i := len(records) - 1; i >= 0; i-- {
			rec := records[i]
			if rec.moved {
				if err := os.Rename(rec.staged.dest, rec.staged.path); err != nil {
					_ = os.Remove(rec.staged.dest)
				}
			}
			if rec.backedUp {
				_ = os.Rename(rec.backup, rec.staged.dest)
			}
		}
	}
	for _, s := range outputs {
		rec := publishRecord{staged: s}
		info, err := os.Lstat(s.dest)
		switch {
		case errors.Is(err, os.ErrNotExist):
		case err != nil || !info.Mode().IsRegular():
			rollback()
			return &RuntimeError{Reason: "could not publish handbrake output"}
		default:
			dir, _ := filepath.Split(s.dest)
			if dir == "" {
				dir = "."
			}
			rec.backup = filepath.Join(dir, ".ncly-handbrake-bak-"+rand.Text())
			if err := os.Rename(s.dest, rec.backup); err != nil {
				rollback()
				return &RuntimeError{Reason: "could not back up handbrake destination"}
			}
			rec.backedUp = true
		}
		records = append(records, rec)
		if err := os.Rename(s.path, s.dest); err != nil {
			rollback()
			return &RuntimeError{Reason: "could not publish handbrake output"}
		}
		records[len(records)-1].moved = true
	}
	for _, rec := range records {
		if rec.backedUp {
			_ = os.Remove(rec.backup)
		}
		rec.staged.moved = true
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
