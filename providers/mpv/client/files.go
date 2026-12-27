package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// IsURL reports whether input begins with a protocol scheme handled by mpv.
func IsURL(input string) bool {
	scheme, rest, found := strings.Cut(input, "://")
	if !found || scheme == "" || rest == "" {
		return false
	}
	for i := range len(scheme) {
		ch := scheme[i]
		letter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		digit := ch >= '0' && ch <= '9'
		punct := ch == '+' || ch == '-' || ch == '.'
		if i == 0 && !letter {
			return false
		}
		if !letter && !digit && !punct {
			return false
		}
	}
	return true
}

// ValidateInputPath checks a local media file or skips filesystem checks for protocol URLs.
func ValidateInputPath(input, field string) error {
	if input == "" {
		return missing(field)
	}
	if IsURL(input) {
		return nil
	}
	return ValidateInputFile(input, field)
}

// ValidateInputFile verifies that path names an existing, readable regular file.
func ValidateInputFile(path, field string) error {
	if path == "" {
		return missing(field)
	}
	if path == "-" {
		return &UsageError{Name: field, HintKey: "regular", Reason: "standard input is not accepted as a file path"}
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &FileNotFoundError{Path: path, Reason: "input file does not exist"}
		}
		return &UsageError{Name: field, HintKey: "regular", Reason: "input file is not readable"}
	}
	if !info.Mode().IsRegular() {
		return &UsageError{Name: field, HintKey: "regular", Reason: "input path must be a regular file"}
	}
	f, err := os.Open(path)
	if err != nil {
		return &UsageError{Name: field, HintKey: "regular", Reason: "input file could not be opened"}
	}
	_ = f.Close()
	return nil
}

// ValidateOutputFile checks that an output path has a usable parent directory and is not a directory.
func ValidateOutputFile(path, field string) error {
	_, _, err := resolveOutputTarget(path, field)
	return err
}

// ValidateIPCServer checks that an IPC socket target has an existing parent directory and is not a regular file or directory.
func ValidateIPCServer(path, field string) error {
	if path == "" {
		return missing(field)
	}
	if path == "-" {
		return &UsageError{Name: field, HintKey: "ipc_server", Reason: "ipc server path must be a local socket path"}
	}
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return &UsageError{Name: field, HintKey: "ipc_server", Reason: "ipc server path already exists as a non-socket entry"}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return &UsageError{Name: field, HintKey: "ipc_server", Reason: "ipc server path could not be inspected"}
	}
	parent := filepath.Dir(filepath.Clean(path))
	pinfo, perr := os.Stat(parent)
	if perr != nil || !pinfo.IsDir() {
		return &UsageError{Name: field, HintKey: "output_directory", Reason: "parent of ipc server path must exist"}
	}
	return nil
}

// IPCServerExists reports whether a Unix socket already exists at path.
func IPCServerExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// ValidateOutputDir checks that a frame output directory is either absent under an existing parent or an existing directory.
func ValidateOutputDir(path, field string) error {
	if path == "" {
		return missing(field)
	}
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return &UsageError{Name: field, HintKey: "output_dir", Reason: "output directory path is not a directory"}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return &UsageError{Name: field, HintKey: "output_dir", Reason: "output directory could not be inspected"}
	}
	parent := filepath.Dir(filepath.Clean(path))
	pinfo, perr := os.Stat(parent)
	if perr != nil || !pinfo.IsDir() {
		return &UsageError{Name: field, HintKey: "output_dir", Reason: "parent of output directory must exist"}
	}
	return nil
}

// ValidateDistinctPaths refuses writing directly over an input file.
func ValidateDistinctPaths(input, output, field string) error {
	if input == "" || output == "" || IsURL(input) {
		return nil
	}
	inInfo, err := os.Stat(input)
	if err != nil {
		return nil
	}
	outInfo, err := os.Stat(output)
	if err != nil {
		return nil
	}
	if os.SameFile(inInfo, outInfo) {
		return &UsageError{Name: field, HintKey: "distinct_output", Reason: "output path must differ from input file"}
	}
	return nil
}

// FileArg protects relative paths beginning with a dash from option parsing.
func FileArg(path string) string {
	if path == "" || path == "." || filepath.IsAbs(path) || IsURL(path) {
		return path
	}
	if _, ok := strings.CutPrefix(path, "./"); ok {
		return path
	}
	if _, ok := strings.CutPrefix(path, "../"); ok {
		return path
	}
	if path == "-" || path[0] == '-' {
		return "./" + path
	}
	return path
}

type stagedOutput struct {
	before   os.FileInfo
	stageDir string
	path     string
	dest     string
	mode     os.FileMode
	moved    bool
}

// stageOutput creates a private staging directory beside dest so side files cannot escape into dest's directory.
func stageOutput(dest string) (*stagedOutput, error) {
	resolved, info, err := resolveOutputTarget(dest, "output")
	if err != nil {
		return nil, err
	}
	dir, base := filepath.Split(resolved)
	if dir == "" {
		dir = "." + string(filepath.Separator)
	}
	stageDir, err := os.MkdirTemp(dir, ".ncly-mpv-stage-")
	if err != nil {
		return nil, &OutputFailedError{Reason: "could not create staged output directory"}
	}
	path := stageDir + "/out" + filepath.Ext(base)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o666)
	if err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, &OutputFailedError{Reason: "could not create staged output file"}
	}
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	} else if st, stErr := file.Stat(); stErr == nil {
		mode = st.Mode().Perm()
	}
	if err := file.Close(); err != nil {
		_ = os.RemoveAll(stageDir)
		return nil, &OutputFailedError{Reason: "could not prepare staged output file"}
	}
	return &stagedOutput{before: info, stageDir: stageDir, path: path, dest: resolved, mode: mode}, nil
}

func (s *stagedOutput) cleanup() {
	if s.stageDir != "" {
		_ = os.RemoveAll(s.stageDir)
	}
}

func (s *stagedOutput) publish(force bool) (int64, error) {
	entries, err := os.ReadDir(s.stageDir)
	if err != nil {
		return 0, &OutputFailedError{Reason: "could not inspect staged output directory"}
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(s.path) {
		return 0, &UsageError{Name: "output", HintKey: "single_file_muxer", Reason: "muxer created additional files that cannot be staged safely"}
	}
	info, err := os.Stat(s.path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, &OutputFailedError{Reason: "mpv produced no output bytes"}
	}
	if err := os.Chmod(s.path, s.mode); err != nil {
		return 0, &OutputFailedError{Reason: "could not set output file permissions"}
	}
	if !force {
		if err := os.Link(s.path, s.dest); err != nil {
			if errors.Is(err, os.ErrExist) {
				return 0, &OverwriteConflictError{Path: s.dest, Reason: "destination appeared before publication"}
			}
			return 0, &OutputFailedError{Reason: "could not link staged output to destination"}
		}
		_ = os.RemoveAll(s.stageDir)
		s.stageDir = ""
		s.moved = true
		return info.Size(), nil
	}
	if err := platform.PublishStaged(platform.StagedFile{Stage: s.path, Path: s.dest, Before: s.before}); err != nil {
		return 0, &OutputFailedError{Reason: "could not move staged output to destination"}
	}
	_ = os.RemoveAll(s.stageDir)
	s.stageDir = ""
	s.moved = true
	return info.Size(), nil
}

func resolveOutputTarget(path, field string) (string, os.FileInfo, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "output must be a regular local file"}
	if path == "" {
		return "", nil, missing(field)
	}
	if path == "-" {
		return "", nil, invalidFile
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
	if parent, err := os.Stat(dir); err != nil || !parent.IsDir() {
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
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = target
	}
	return "", errors.New("too many output symlinks")
}

func missing(name string) *UsageError {
	return &UsageError{Name: name, HintKey: "required", Reason: name + " is required"}
}
