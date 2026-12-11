package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const maxSymlinkHops = 40

type InputKind uint8

const (
	InputFile InputKind = iota
	InputDir
	InputVirtual
)

type InputInfo struct {
	Raw          string
	Kind         InputKind
	SourceDir    string
	EffectiveDir string
	Stem         string
}

// ResolveSymlinkChain resolves symlinks hop-by-hop without cleaning before resolution.
func ResolveSymlinkChain(path string) (string, bool, error) {
	cur := path
	for range maxSymlinkHops {
		info, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			resolved, pErr := resolveMissingParent(cur)
			return resolved, false, pErr
		}
		if err != nil {
			return "", false, err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			resolved, rErr := filepath.EvalSymlinks(cur)
			if rErr != nil {
				return "", false, rErr
			}
			return resolved, true, nil
		}
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return resolved, true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
		target, err := os.Readlink(cur)
		if err != nil {
			return "", false, err
		}
		if !filepath.IsAbs(target) {
			dir, _ := filepath.Split(cur)
			target = dir + target
		}
		cur = target
	}
	return "", false, errors.New("too many symlinks")
}

func resolveMissingParent(path string) (string, error) {
	dir, base := filepath.Split(path)
	if base == "" {
		return path, nil
	}
	if dir == "" {
		return path, nil
	}
	parent := strings.TrimSuffix(dir, string(os.PathSeparator))
	if parent == "" {
		parent = string(os.PathSeparator)
	}
	resolvedParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return path, nil
	}
	return resolvedParent + string(os.PathSeparator) + base, nil
}

func rawDir(path string) string {
	dir, _ := filepath.Split(path)
	if dir == "" {
		return "."
	}
	return dir
}

// ValidateOutputDir requires an existing directory and returns its resolved path.
func ValidateOutputDir(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", &DirectoryNotFoundError{Path: path, Reason: "directory does not exist"}
	}
	if err != nil || !info.IsDir() {
		return "", &DirectoryNotFoundError{Path: path, Reason: "directory path must be an existing directory"}
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", &DirectoryNotFoundError{Path: path, Reason: err.Error()}
	}
	return resolved, nil
}

// ValidateCacheDir checks that the cache directory is usable and holds no symlinked DBM files.
func ValidateCacheDir(path string) (string, error) {
	if path == "" {
		return "", &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cache directory cannot be empty"}
	}
	trimmed := strings.TrimRight(path, string(os.PathSeparator))
	if trimmed == "" {
		trimmed = string(os.PathSeparator)
	}
	resolved, exists, err := ResolveSymlinkChain(trimmed)
	if err != nil {
		return "", &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cache directory cannot be resolved"}
	}
	if exists {
		info, statErr := os.Stat(resolved)
		if statErr != nil || !info.IsDir() {
			return "", &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cache directory must be a directory"}
		}
		if err := checkNoSymlinkedCacheFiles(resolved); err != nil {
			return "", err
		}
		return resolved, nil
	}
	parent := rawDir(resolved)
	pInfo, pErr := os.Stat(parent)
	if pErr != nil || !pInfo.IsDir() {
		return "", &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cache directory parent must exist"}
	}
	return resolved, nil
}

func checkNoSymlinkedCacheFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cache directory is not readable"}
	}
	for _, entry := range entries {
		if !isCacheFileName(entry.Name()) {
			continue
		}
		info, err := os.Lstat(dir + string(os.PathSeparator) + entry.Name())
		if err != nil {
			return &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: "cannot inspect cache entry"}
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return &UsageError{Name: "cache-dir", HintKey: "cache_symlink", Reason: "cache file must not be a symlink"}
		}
	}
	return nil
}

func isCacheFileName(name string) bool {
	if name == "subliminal.dbm" {
		return true
	}
	if _, ok := strings.CutPrefix(name, "subliminal.dbm."); ok {
		return true
	}
	_, ok := strings.CutPrefix(name, "subliminal.dbm-")
	return ok
}

// ValidateLogfile checks POSIX symlink safety and input aliasing for --logfile.
func ValidateLogfile(path string, protected []string) error {
	if path == "" {
		return nil
	}
	resolved, exists, err := ResolveSymlinkChain(path)
	if err != nil {
		return &UsageError{Name: "logfile", HintKey: "logfile", Reason: "logfile path cannot be resolved"}
	}
	_, base := filepath.Split(resolved)
	if base == "" {
		return &UsageError{Name: "logfile", HintKey: "logfile", Reason: "logfile must name a file"}
	}
	parent := rawDir(resolved)
	pInfo, pErr := os.Stat(parent)
	if pErr != nil || !pInfo.IsDir() {
		return &UsageError{Name: "logfile", HintKey: "logfile", Reason: "logfile parent directory must exist"}
	}
	if exists {
		info, sErr := os.Stat(resolved)
		if sErr != nil || !info.Mode().IsRegular() {
			return &UsageError{Name: "logfile", HintKey: "logfile", Reason: "logfile must be a regular file"}
		}
	}
	for _, other := range protected {
		if samePathOrFile(path, resolved, other) {
			return &UsageError{Name: "logfile", HintKey: "logfile_alias", Reason: "logfile cannot alias an input or config file"}
		}
	}
	return nil
}

func samePathOrFile(rawA, resolvedA, rawB string) bool {
	if rawB == "" {
		return false
	}
	if rawA == rawB || resolvedA == rawB {
		return true
	}
	infoA, errA := os.Stat(rawA)
	infoB, errB := os.Stat(rawB)
	if errA == nil && errB == nil && os.SameFile(infoA, infoB) {
		return true
	}
	resB, existsB, errRes := ResolveSymlinkChain(rawB)
	if errRes == nil {
		if resolvedA == resB {
			return true
		}
		if existsB {
			rInfoA, rErrA := os.Stat(resolvedA)
			rInfoB, rErrB := os.Stat(resB)
			if rErrA == nil && rErrB == nil && os.SameFile(rInfoA, rInfoB) {
				return true
			}
		}
	}
	aDir, aBase := filepath.Split(resolvedA)
	bDir, bBase := filepath.Split(rawB)
	if aBase != "" && aBase == bBase && sameDirectory(aDir, bDir) {
		return true
	}
	return false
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
