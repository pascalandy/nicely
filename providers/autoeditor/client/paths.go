package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// ResolvedTarget holds the canonical filesystem location of an output path.
type ResolvedTarget struct {
	Raw      string
	Resolved string
	Dir      string
	Base     string
	Info     os.FileInfo
}

func inputFileError(path, field string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	}
	return &UsageError{Name: field, HintKey: "regular", Reason: "input must be a regular file"}
}

// ValidateInputFile requires an existing regular file, following symlinks.
func ValidateInputFile(path, field string) error {
	if path == "" || path == "-" {
		return &UsageError{Name: field, HintKey: "regular", Reason: "input must be a regular local file"}
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return inputFileError(path, field, err)
	}
	return nil
}

// ValidateExecutableFile requires an existing regular file with execute permission.
func ValidateExecutableFile(path, field string) error {
	if err := ValidateInputFile(path, field); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o111 == 0 {
		return &UsageError{Name: field, HintKey: "executable", Reason: "path must be an executable file"}
	}
	return nil
}

// ResolveExecutablePath resolves an executable path against the physical working directory.
func ResolveExecutablePath(path, field string) (string, error) {
	if err := ValidateExecutableFile(path, field); err != nil {
		return "", err
	}
	dir, base := filepath.Split(path)
	if dir == "" {
		dir = "."
	}
	if !filepath.IsAbs(dir) {
		cwd, err := unix.Getwd()
		if err != nil {
			return "", &UsageError{Name: field, HintKey: "executable", Reason: "could not determine working directory"}
		}
		dir = joinDirBase(cwd, dir)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", &UsageError{Name: field, HintKey: "executable", Reason: "could not resolve executable directory"}
	}
	return joinDirBase(realDir, base), nil
}

// ResolveOutputTarget resolves symlinks POSIX-first without Clean/Abs/Join beforehand.
func ResolveOutputTarget(path, field string) (ResolvedTarget, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "output must be a regular local file"}
	if path == "" || path == "-" || strings.IndexByte(path, 0) >= 0 {
		return ResolvedTarget{}, invalidFile
	}
	invalidDir := &UsageError{Name: field, HintKey: "output_directory", Reason: "output needs an existing parent directory"}
	followed, err := followDestinationSymlinks(path)
	if err != nil {
		return ResolvedTarget{}, invalidDir
	}
	dir, base := filepath.Split(followed)
	if base == "" || base == "." || base == ".." {
		return ResolvedTarget{}, invalidFile
	}
	if dir == "" {
		dir = "."
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return ResolvedTarget{}, invalidDir
	}
	parent, err := os.Stat(realDir)
	if err != nil || !parent.IsDir() {
		return ResolvedTarget{}, invalidDir
	}
	if err := unix.Access(realDir, unix.W_OK|unix.X_OK); err != nil {
		return ResolvedTarget{}, &UsageError{Name: field, HintKey: "output_writable", Reason: "output directory is not writable"}
	}
	canonical := joinDirBase(realDir, base)
	info, err := os.Stat(canonical)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ResolvedTarget{}, invalidDir
	}
	if info != nil && !info.Mode().IsRegular() {
		return ResolvedTarget{}, invalidFile
	}
	return ResolvedTarget{
		Raw:      path,
		Resolved: canonical,
		Dir:      realDir,
		Base:     base,
		Info:     info,
	}, nil
}

func followDestinationSymlinks(path string) (string, error) {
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
	return "", errors.New("too many output symlinks")
}

func joinDirBase(realDir, base string) string {
	if realDir == string(os.PathSeparator) {
		return realDir + base
	}
	return realDir + string(os.PathSeparator) + base
}

// ValidateDistinctPaths rejects paths naming the same file across symlinks and aliases.
func ValidateDistinctPaths(inputPath, outputPath, field string) error {
	if inputPath == "" || outputPath == "" {
		return nil
	}
	target, err := ResolveOutputTarget(outputPath, field)
	if err != nil {
		return err
	}
	return ValidateDistinctFromTarget(inputPath, target, field)
}

// ValidateDistinctFromTarget rejects an input that aliases a resolved output target.
func ValidateDistinctFromTarget(inputPath string, target ResolvedTarget, field string) error {
	if inputPath == "" {
		return nil
	}
	inRaw, inRawErr := os.Stat(inputPath)
	outRaw, outRawErr := os.Stat(target.Raw)
	if inputPath == target.Raw || inputPath == target.Resolved ||
		(inRawErr == nil && outRawErr == nil && os.SameFile(inRaw, outRaw)) ||
		(inRawErr == nil && target.Info != nil && os.SameFile(inRaw, target.Info)) {
		return distinctPathError(field)
	}
	candidates := []string{inputPath}
	if resolvedIn, err := filepath.EvalSymlinks(inputPath); err == nil && resolvedIn != inputPath {
		candidates = append(candidates, resolvedIn)
	}
	for _, candidate := range candidates {
		inDir, inBase := filepath.Split(candidate)
		if inBase == target.Base && sameDirectory(inDir, target.Dir) {
			return distinctPathError(field)
		}
	}
	return nil
}

func distinctPathError(field string) *UsageError {
	key := "distinct_paths"
	if field == "output" {
		key = "distinct_input_output"
	}
	return &UsageError{Name: field, HintKey: key, Reason: "input and output paths must be distinct"}
}

func sameDirectory(first, second string) bool {
	if first == "" {
		first = "."
	}
	if second == "" {
		second = "."
	}
	a, aErr := os.Stat(first)
	b, bErr := os.Stat(second)
	return aErr == nil && bErr == nil && a.IsDir() && b.IsDir() && os.SameFile(a, b)
}

// OutputExists reports whether raw or resolved output already exists on disk.
func OutputExists(target ResolvedTarget, field string) (bool, error) {
	if target.Info != nil {
		return true, nil
	}
	rawInfo, err := os.Lstat(target.Raw)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	case err != nil:
		return false, &UsageError{Name: field, HintKey: "output_directory", Reason: err.Error()}
	case rawInfo.IsDir():
		return false, &UsageError{Name: field, HintKey: "output_file", Reason: "output cannot be a directory"}
	default:
		return true, nil
	}
}

// DefaultOutputPath derives auto-editor's default <stem>_ALTERED<ext> path.
func DefaultOutputPath(input string) string {
	dir, base := filepath.Split(input)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	return dir + stem + "_ALTERED" + ext
}

// DefaultExportPath derives auto-editor's default <stem>_ALTERED<formatExt> path.
func DefaultExportPath(input, formatExt string) string {
	dir, base := filepath.Split(input)
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	return dir + stem + "_ALTERED" + formatExt
}
