package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// allowedOutputExts limits outputs to single-file video and GIF containers.
var allowedOutputExts = map[string]bool{
	".mp4":  true,
	".m4v":  true,
	".mov":  true,
	".mkv":  true,
	".webm": true,
	".gif":  true,
	".avi":  true,
}

// OutputTarget holds the raw and symlink-resolved destination metadata.
type OutputTarget struct {
	Raw            string
	Resolved       string
	Ext            string
	ExistingInfo   os.FileInfo
	RawExists      bool
	ResolvedExists bool
}

func inputFileError(path, field string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	}
	return &UsageError{Name: field, HintKey: "regular", Reason: "editly input must be a regular file"}
}

// ValidateInputFile requires a regular file and follows symlinks.
func ValidateInputFile(path, field string) error {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return &UsageError{Name: field, HintKey: "regular", Reason: "editly input must be a regular file"}
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return inputFileError(path, field, err)
	}
	return nil
}

// ResolveOutputTarget resolves symlinks in POSIX order without premature path cleaning.
func ResolveOutputTarget(path, field string) (OutputTarget, error) {
	invalidFile := &UsageError{Name: field, HintKey: "output_file", Reason: "editly output must be a regular local file"}
	invalidDir := &UsageError{Name: field, HintKey: "output_directory", Reason: "editly output needs an existing parent directory"}
	if path == "" || path == "-" || strings.IndexByte(path, 0) >= 0 {
		return OutputTarget{}, invalidFile
	}
	rawInfo, rawErr := os.Lstat(path)
	if rawErr != nil && !errors.Is(rawErr, os.ErrNotExist) {
		return OutputTarget{}, invalidDir
	}
	if rawErr == nil && rawInfo.IsDir() {
		return OutputTarget{}, invalidFile
	}
	resolved, err := resolveDestination(path)
	if err != nil {
		return OutputTarget{}, invalidDir
	}
	dir, base := filepath.Split(resolved)
	if base == "" || base == "." || base == ".." {
		return OutputTarget{}, invalidFile
	}
	ext := filepath.Ext(base)
	if len(ext) <= 1 || len(base) <= len(ext) || !allowedOutputExts[strings.ToLower(ext)] {
		return OutputTarget{}, &UsageError{Name: field, HintKey: "output_extension", Reason: "editly output needs a supported single-file media extension"}
	}
	if dir == "" {
		dir = "."
	}
	parentInfo, err := os.Stat(dir)
	if err != nil || !parentInfo.IsDir() {
		return OutputTarget{}, invalidDir
	}
	info, statErr := os.Stat(resolved)
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return OutputTarget{}, invalidDir
	}
	if info != nil && !info.Mode().IsRegular() {
		return OutputTarget{}, invalidFile
	}
	return OutputTarget{
		Raw:            path,
		Resolved:       resolved,
		Ext:            ext,
		ExistingInfo:   info,
		RawExists:      rawErr == nil,
		ResolvedExists: info != nil,
	}, nil
}

func resolveDestination(path string) (string, error) {
	for range 40 {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return resolveMissingLeaf(path)
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			return filepath.EvalSymlinks(path)
		}
		resolved, evalErr := filepath.EvalSymlinks(path)
		if !errors.Is(evalErr, os.ErrNotExist) {
			return resolved, evalErr
		}
		target, linkErr := os.Readlink(path)
		if linkErr != nil {
			return "", linkErr
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(path)
			target = dir + target
		}
		path = target
	}
	return "", errors.New("too many editly output symlinks")
}

func resolveMissingLeaf(path string) (string, error) {
	dir, base := filepath.Split(path)
	if base == "" || base == "." || base == ".." {
		return "", errors.New("output path has no file name")
	}
	parent := dir
	if parent == "" {
		parent = "."
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return "", err
	}
	parentInfo, err := os.Stat(resolvedParent)
	if err != nil || !parentInfo.IsDir() {
		return "", errors.New("output parent is not a directory")
	}
	if resolvedParent == string(os.PathSeparator) {
		return resolvedParent + base, nil
	}
	return resolvedParent + string(os.PathSeparator) + base, nil
}

// ValidateDistinctPaths rejects paths that name the same file across symlinks and parent aliases.
func ValidateDistinctPaths(inputPath string, target OutputTarget, field string) error {
	if inputPath == "" || target.Raw == "" {
		return nil
	}
	inInfo, inErr := os.Stat(inputPath)
	inResolved, inEvalErr := filepath.EvalSymlinks(inputPath)
	candidates := []string{target.Raw, target.Resolved}
	for _, out := range candidates {
		if out == "" {
			continue
		}
		if inputPath == out || (inEvalErr == nil && inResolved == out) {
			return distinctPathError(field)
		}
		if outInfo, outErr := os.Stat(out); inErr == nil && outErr == nil && os.SameFile(inInfo, outInfo) {
			return distinctPathError(field)
		}
		if sameParentAndName(inputPath, out) || (inEvalErr == nil && sameParentAndName(inResolved, out)) {
			return distinctPathError(field)
		}
	}
	return nil
}

func distinctPathError(field string) error {
	return &UsageError{Name: field, HintKey: "distinct_input_output", Reason: "editly input and output paths must be distinct"}
}

func sameParentAndName(first, second string) bool {
	aDir, aName := filepath.Split(first)
	bDir, bName := filepath.Split(second)
	if aName == "" || aName != bName {
		return false
	}
	return sameDirectory(aDir, bDir)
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
	return aErr == nil && bErr == nil && a.IsDir() && os.SameFile(a, b)
}

// fileArg distinguishes relative paths from editly option flags.
func fileArg(path string) string {
	if path == "" || path == "." || filepath.IsAbs(path) {
		return path
	}
	if _, explicit := strings.CutPrefix(path, "./"); explicit {
		return path
	}
	if _, parent := strings.CutPrefix(path, "../"); parent {
		return path
	}
	return "./" + path
}

// IsHTTPURL reports whether value starts with http:// or https://.
func IsHTTPURL(value string) bool {
	if _, ok := strings.CutPrefix(value, "http://"); ok {
		return true
	}
	_, ok := strings.CutPrefix(value, "https://")
	return ok
}

// IsTitleClip extracts the text from a title:<text> clip operand.
func IsTitleClip(value string) (string, bool) {
	return strings.CutPrefix(value, "title:")
}

// IsSpecFilename reports whether value ends with .json, .json5, or .js.
func IsSpecFilename(value string) bool {
	lower := strings.ToLower(value)
	for _, ext := range []string{".json", ".json5", ".js"} {
		if _, ok := strings.CutSuffix(lower, ext); ok {
			return true
		}
	}
	return false
}
