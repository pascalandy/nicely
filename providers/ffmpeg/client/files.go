package client

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

func inputFileError(path, field string, err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return &FileNotFoundError{Path: path, Reason: err.Error()}
	}
	return &UsageError{Name: field, HintKey: "regular", Reason: "ffmpeg input must be a regular file"}
}

// ValidateInputFile requires a regular file and follows symlinks.
func ValidateInputFile(path, field string) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return inputFileError(path, field, err)
	}
	return nil
}

// ValidateOutputFile requires a regular destination or a new file in an existing directory.
func ValidateOutputFile(path, field string) error {
	_, _, err := resolveOutputTarget(path, field)
	return err
}

func validateWritePaths(input, output string) error {
	if err := ValidateOutputFile(output, "output"); err != nil {
		return err
	}
	return ValidateDistinctPaths(input, output, "output")
}

// ValidateDistinctPaths rejects paths that name the same file, including symlink aliases.
func ValidateDistinctPaths(first, second, field string) error {
	if first == "" || second == "" {
		return nil
	}
	firstPaths := aliasCandidates(first)
	secondPaths := aliasCandidates(second)
	for _, aPath := range firstPaths {
		a, aErr := os.Stat(aPath)
		aDir, aName := filepath.Split(aPath)
		for _, bPath := range secondPaths {
			b, bErr := os.Stat(bPath)
			match := aPath == bPath || aErr == nil && bErr == nil && os.SameFile(a, b)
			bDir, bName := filepath.Split(bPath)
			if match || aName != "" && aName == bName && sameDirectory(aDir, bDir) {
				key := "distinct_paths"
				if field == "output" {
					key = "distinct_input_output"
				}
				return &UsageError{Name: field, HintKey: key, Reason: "ffmpeg input and output paths must be distinct"}
			}
		}
	}
	return nil
}

func aliasCandidates(path string) []string {
	out := []string{path}
	add := func(p string) {
		if p == "" {
			return
		}
		for _, existing := range out {
			if existing == p {
				return
			}
		}
		out = append(out, p)
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		add(resolved)
	}
	if resolved, err := resolveDestination(path); err == nil {
		add(resolved)
		if evaled, err := filepath.EvalSymlinks(resolved); err == nil {
			add(evaled)
		} else {
			dir, base := filepath.Split(resolved)
			if base != "" {
				lookup := dir
				if lookup == "" {
					lookup = "."
				}
				if realDir, dirErr := filepath.EvalSymlinks(lookup); dirErr == nil {
					add(filepath.Join(realDir, base))
				}
			}
		}
	}
	return out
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

type framePattern struct {
	dir    string
	prefix string
	suffix string
	isPat  bool
}

// parseFramePattern mirrors FFmpeg's av_get_frame_filename2 expansion across the full path.
func parseFramePattern(pattern string) (framePattern, error) {
	if pattern == "" {
		return framePattern{}, nil
	}
	var pre, suf strings.Builder
	found := false
	invalidPct := false
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '%' {
			if found {
				suf.WriteByte(pattern[i])
			} else {
				pre.WriteByte(pattern[i])
			}
			continue
		}
		if i+1 < len(pattern) && pattern[i+1] == '%' {
			if found {
				suf.WriteByte('%')
			} else {
				pre.WriteByte('%')
			}
			i++
			continue
		}
		j := i + 1
		for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
			j++
		}
		if j < len(pattern) && pattern[j] == 'd' {
			if found {
				return framePattern{}, &UsageError{
					Name: "output", HintKey: "frame_pattern",
					Reason: "ffmpeg frame pattern accepts at most one %d placeholder",
				}
			}
			found = true
			i = j
			continue
		}
		invalidPct = true
		if found {
			suf.WriteByte(pattern[i])
		} else {
			pre.WriteByte(pattern[i])
		}
	}
	if !found {
		return framePattern{isPat: false}, nil
	}
	if invalidPct {
		return framePattern{}, &UsageError{
			Name: "output", HintKey: "frame_pattern",
			Reason: "ffmpeg frame pattern contains an unsupported % specifier",
		}
	}
	suffix := suf.String()
	if strings.IndexByte(suffix, '/') >= 0 || strings.IndexByte(suffix, os.PathSeparator) >= 0 {
		return framePattern{}, &UsageError{
			Name: "output", HintKey: "frame_pattern",
			Reason: "ffmpeg frame pattern placeholder must appear in the filename, not a directory",
		}
	}
	dir, basePrefix := filepath.Split(pre.String())
	return framePattern{dir: dir, prefix: basePrefix, suffix: suffix, isPat: true}, nil
}

// ValidateFramePattern validates image2 printf pattern syntax before dry-run or execution.
func ValidateFramePattern(pattern, field string) error {
	_, err := parseFramePattern(pattern)
	if err != nil {
		var u *UsageError
		if errors.As(err, &u) && field != "" {
			u.Name = field
		}
		return err
	}
	return nil
}

// PatternDir returns the expanded target directory for a frame pattern.
func PatternDir(pattern string) string {
	fp, err := parseFramePattern(pattern)
	if err == nil && fp.isPat {
		if fp.dir == "" {
			return "."
		}
		return fp.dir
	}
	dir, _ := filepath.Split(pattern)
	if dir == "" {
		return "."
	}
	return dir
}

// MatchesFramePattern reports whether name can be produced by an image2 pattern.
func MatchesFramePattern(pattern, name string) bool {
	if pattern == "" {
		return false
	}
	fp, err := parseFramePattern(pattern)
	if err != nil {
		return false
	}
	if !fp.isPat {
		return pattern == name
	}
	return fp.matchName(name)
}

func (fp framePattern) matchName(name string) bool {
	rest, found := strings.CutPrefix(name, fp.prefix)
	if !found {
		return false
	}
	digits, found := strings.CutSuffix(rest, fp.suffix)
	if !found || digits == "" {
		return false
	}
	for i := range len(digits) {
		if digits[i] < '0' || digits[i] > '9' {
			return false
		}
	}
	_, err := strconv.Atoi(digits)
	return err == nil
}

// ValidateOutputPattern rejects generated frame filenames that overwrite an input.
func ValidateOutputPattern(input, pattern, field string) error {
	fp, err := parseFramePattern(pattern)
	if err != nil {
		return err
	}
	inputInfo, err := os.Stat(input)
	if err != nil {
		return inputFileError(input, "input", err)
	}
	resolved, err := filepath.EvalSymlinks(input)
	if err != nil {
		return inputFileError(input, "input", err)
	}
	dir := fp.dir
	if !fp.isPat {
		dir, _ = filepath.Split(pattern)
	}
	for _, path := range []string{input, resolved} {
		inputDir, inputBase := filepath.Split(path)
		matched := (!fp.isPat && filepath.Base(pattern) == inputBase) || (fp.isPat && fp.matchName(inputBase))
		if matched && sameDirectory(dir, inputDir) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "generated frames would overwrite the input"}
		}
	}
	lookupDir := dir
	if lookupDir == "" {
		lookupDir = "."
	}
	entries, err := os.ReadDir(lookupDir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		matched := (!fp.isPat && filepath.Base(pattern) == entry.Name()) || (fp.isPat && platform.MatchesGenerated(dir, entry.Name(), fp.prefix, fp.suffix, fp.matchName))
		if !matched {
			continue
		}
		info, statErr := os.Stat(dir + entry.Name())
		if statErr == nil && os.SameFile(inputInfo, info) {
			return &UsageError{Name: field, HintKey: "output_pattern_input", Reason: "generated frames would overwrite the input"}
		}
	}
	return nil
}

// IsPattern reports whether path contains an image2 printf placeholder.
func IsPattern(path string) bool {
	fp, err := parseFramePattern(path)
	return err == nil && fp.isPat
}

// PatternMatches lists files in pattern's expanded directory matching its frame format.
func PatternMatches(pattern string) ([]string, error) {
	fp, err := parseFramePattern(pattern)
	if err != nil {
		return nil, err
	}
	dir := fp.dir
	if !fp.isPat {
		dir, _ = filepath.Split(pattern)
	}
	lookup := dir
	if lookup == "" {
		lookup = "."
	}
	entries, err := os.ReadDir(lookup)
	if err != nil {
		return nil, err
	}
	var matched []string
	for _, entry := range entries {
		if (!fp.isPat && filepath.Base(pattern) == entry.Name()) || (fp.isPat && platform.MatchesGenerated(dir, entry.Name(), fp.prefix, fp.suffix, fp.matchName)) {
			matched = append(matched, dir+entry.Name())
		}
	}
	return matched, nil
}
