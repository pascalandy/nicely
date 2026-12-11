package client

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ValidateInputPath checks one positional path operand and resolves its output directory.
func ValidateInputPath(path, outputDir string) (InputInfo, error) {
	if path == "" {
		return InputInfo{}, &UsageError{Name: "paths", HintKey: "paths", Reason: "input path cannot be empty"}
	}
	linfo, lerr := os.Lstat(path)
	if lerr != nil && !errors.Is(lerr, os.ErrNotExist) {
		return InputInfo{}, &UsageError{Name: "paths", HintKey: "paths", Reason: "cannot inspect input path"}
	}
	if lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			return InputInfo{}, &UsageError{Name: "paths", HintKey: "broken_symlink", Reason: "input symlink target does not exist"}
		}
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		effDir, dErr := effectiveDir(rawDir(path), outputDir)
		if dErr != nil {
			return InputInfo{}, dErr
		}
		return InputInfo{Raw: path, Kind: InputVirtual, EffectiveDir: effDir, Stem: fileStem(path)}, nil
	}
	if err != nil {
		return InputInfo{}, &UsageError{Name: "paths", HintKey: "paths", Reason: "cannot inspect input path"}
	}
	if info.IsDir() {
		srcDir, sErr := ValidateOutputDir(path)
		if sErr != nil {
			return InputInfo{}, sErr
		}
		effDir := srcDir
		if outputDir != "" {
			effDir = outputDir
		}
		return InputInfo{Raw: path, Kind: InputDir, SourceDir: srcDir, EffectiveDir: effDir}, nil
	}
	if !info.Mode().IsRegular() {
		return InputInfo{}, &UsageError{Name: "paths", HintKey: "input_type", Reason: "input path must be a regular file or directory"}
	}
	effDir, dErr := effectiveDir(rawDir(path), outputDir)
	if dErr != nil {
		return InputInfo{}, dErr
	}
	return InputInfo{Raw: path, Kind: InputFile, EffectiveDir: effDir, Stem: fileStem(path)}, nil
}

func effectiveDir(fallback, override string) (string, error) {
	target := fallback
	if override != "" {
		target = override
	}
	return ValidateOutputDir(target)
}

// InspectSubtitleConflicts detects symlink aliases and existing subtitles that would be overwritten.
func InspectSubtitleConflicts(inputs []InputInfo, req DownloadRequest) ([]string, error) {
	protected := make([]string, 0, len(inputs)+2)
	for _, in := range inputs {
		if in.Kind == InputFile {
			protected = append(protected, in.Raw)
		}
	}
	if req.Config != "" {
		protected = append(protected, req.Config)
	}
	if req.Logfile != "" {
		protected = append(protected, req.Logfile)
	}
	var conflicts []string
	seen := map[string]bool{}
	for _, in := range inputs {
		targets, err := candidateVideos(in)
		if err != nil {
			return nil, err
		}
		for _, video := range targets {
			dir := video.dir
			if req.Directory != "" {
				dir = in.EffectiveDir
			}
			found, err := scanDirConflicts(dir, video.stem, protected, req)
			if err != nil {
				return nil, err
			}
			for _, p := range found {
				if !seen[p] {
					seen[p] = true
					conflicts = append(conflicts, p)
				}
			}
		}
	}
	slices.Sort(conflicts)
	return conflicts, nil
}

type videoTarget struct {
	dir  string
	stem string
}

func candidateVideos(in InputInfo) ([]videoTarget, error) {
	if in.Kind != InputDir {
		return []videoTarget{{dir: in.EffectiveDir, stem: in.Stem}}, nil
	}
	var out []videoTarget
	err := filepath.WalkDir(in.SourceDir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			_, hidden := strings.CutPrefix(name, ".")
			if path != in.SourceDir && (hidden || strings.ToLower(name) == "sample") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if hasVideoExtension(d.Name()) {
			out = append(out, videoTarget{dir: strings.TrimSuffix(rawDir(path), string(os.PathSeparator)), stem: fileStem(path)})
		}
		return nil
	})
	if err != nil {
		return nil, &UsageError{Name: "paths", HintKey: "paths", Reason: "cannot walk input directory"}
	}
	return out, nil
}

func scanDirConflicts(dir, stem string, protected []string, req DownloadRequest) ([]string, error) {
	if stem == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &DirectoryNotFoundError{Path: dir, Reason: "cannot read subtitle directory"}
	}
	var conflicts []string
	for _, entry := range entries {
		name := entry.Name()
		if !matchesVideoSubtitle(name, stem) {
			continue
		}
		full := dir + string(os.PathSeparator) + name
		linfo, lerr := os.Lstat(full)
		if lerr != nil {
			continue
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			resolved, exists, rErr := ResolveSymlinkChain(full)
			if rErr != nil {
				return nil, &UsageError{Name: "directory", HintKey: "symlink_alias", Reason: "subtitle symlink cannot be resolved"}
			}
			for _, other := range protected {
				if samePathOrFile(full, resolved, other) {
					return nil, &UsageError{Name: "directory", HintKey: "symlink_alias", Reason: "subtitle symlink aliases a protected file"}
				}
			}
			if !exists {
				parent := rawDir(resolved)
				if pInfo, pErr := os.Stat(parent); pErr != nil || !pInfo.IsDir() {
					return nil, &DirectoryNotFoundError{Path: parent, Reason: "dangling subtitle symlink parent does not exist"}
				}
				conflicts = append(conflicts, full)
				continue
			}
			if req.Force || req.ForceExternalSubtitles {
				conflicts = append(conflicts, full)
			}
			continue
		}
		if req.Force || req.ForceExternalSubtitles {
			conflicts = append(conflicts, full)
		}
	}
	return conflicts, nil
}

func matchesVideoSubtitle(filename, stem string) bool {
	if !hasSubtitleExtension(filename) {
		return false
	}
	rest, ok := strings.CutPrefix(filename, stem+".")
	return ok && rest != ""
}

type fileSnap struct {
	size    int64
	modTime time.Time
}

func snapshotSubtitleDir(dir string, recursive bool) (map[string]fileSnap, error) {
	snap := make(map[string]fileSnap)
	if !recursive {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !hasSubtitleExtension(entry.Name()) {
				continue
			}
			full := dir + string(os.PathSeparator) + entry.Name()
			if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
				snap[full] = fileSnap{size: info.Size(), modTime: info.ModTime()}
			}
		}
		return snap, nil
	}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			_, hidden := strings.CutPrefix(d.Name(), ".")
			if path != dir && hidden {
				return filepath.SkipDir
			}
			return nil
		}
		if !hasSubtitleExtension(d.Name()) {
			return nil
		}
		if info, sErr := os.Stat(path); sErr == nil && info.Mode().IsRegular() {
			snap[path] = fileSnap{size: info.Size(), modTime: info.ModTime()}
		}
		return nil
	})
	return snap, err
}

func diffSubtitleFiles(before, after map[string]fileSnap, stem string, allowUnchanged bool) []string {
	var saved []string
	for path, now := range after {
		_, base := filepath.Split(path)
		if stem != "" && !matchesVideoSubtitle(base, stem) {
			continue
		}
		prev, existed := before[path]
		if !existed || prev.size != now.size || !prev.modTime.Equal(now.modTime) {
			saved = append(saved, path)
		}
	}
	if len(saved) == 0 && allowUnchanged {
		for path, now := range after {
			_, base := filepath.Split(path)
			if stem != "" && !matchesVideoSubtitle(base, stem) {
				continue
			}
			if now.size > 0 {
				saved = append(saved, path)
			}
		}
	}
	slices.Sort(saved)
	return saved
}

func hasVideoExtension(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(videoExtensions, ext)
}

var videoExtensions = []string{
	".3g2", ".3gp", ".3gp2", ".3gpp", ".60d", ".ajp", ".asf", ".asx", ".avchd", ".avi",
	".bik", ".bix", ".box", ".cam", ".dat", ".divx", ".dmf", ".dv", ".dvr-ms", ".evo",
	".flc", ".fli", ".flic", ".flv", ".flx", ".gvi", ".gvp", ".h264", ".m1v", ".m2p",
	".m2ts", ".m2v", ".m4e", ".m4v", ".mjp", ".mjpeg", ".mjpg", ".mk3d", ".mkv", ".moov",
	".mov", ".movhd", ".movie", ".movx", ".mp4", ".mpe", ".mpeg", ".mpg", ".mpv", ".mpv2",
	".mxf", ".nsv", ".nut", ".ogg", ".ogm", ".ogv", ".omf", ".ps", ".qt", ".ram",
	".rm", ".rmvb", ".swf", ".ts", ".vfw", ".vid", ".video", ".viv", ".vivo", ".vob",
	".vro", ".webm", ".wm", ".wmv", ".wmx", ".wrap", ".wvx", ".wx", ".x264", ".xvid",
}
