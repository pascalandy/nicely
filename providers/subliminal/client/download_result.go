package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type snapKey struct {
	dir       string
	recursive bool
}

func snapshotAllDirs(plan DownloadPlan) (map[snapKey]map[string]fileSnap, error) {
	snaps := make(map[snapKey]map[string]fileSnap)
	for _, in := range plan.Inputs {
		key := snapKey{dir: in.EffectiveDir, recursive: in.Kind == InputDir && plan.OutputDir == ""}
		if _, seen := snaps[key]; seen {
			continue
		}
		s, err := snapshotSubtitleDir(key.dir, key.recursive)
		if err != nil {
			return nil, &DirectoryNotFoundError{Path: key.dir, Reason: err.Error()}
		}
		snaps[key] = s
	}
	return snaps, nil
}

// cleanupEmptyNewSubtitles removes 0-byte orphan subtitles created during a failed save.
func cleanupEmptyNewSubtitles(plan DownloadPlan, before map[snapKey]map[string]fileSnap) {
	after, err := snapshotAllDirs(plan)
	if err != nil {
		return
	}
	for key, files := range after {
		prev := before[key]
		for path, snap := range files {
			if snap.size != 0 {
				continue
			}
			if _, existed := prev[path]; existed {
				continue
			}
			if info, lErr := os.Lstat(path); lErr == nil && info.Mode().IsRegular() {
				_ = os.Remove(path)
			}
		}
	}
}

func buildDownloadResult(
	plan DownloadPlan,
	parsed ParsedDownload,
	before, after map[snapKey]map[string]fileSnap,
	configWarnings []string,
	allowUnchanged bool,
) (DownloadResult, error) {
	items := make([]ItemOutcome, len(plan.Inputs))
	dlUsed := make([]bool, len(parsed.Downloads))
	igUsed := make([]bool, len(parsed.IgnoredVideos))

	for i, in := range plan.Inputs {
		if in.Kind == InputDir {
			continue
		}
		items[i] = matchFileItem(in, parsed, before, after, dlUsed, igUsed, allowUnchanged)
	}
	for i, in := range plan.Inputs {
		if in.Kind != InputDir {
			continue
		}
		items[i] = matchDirItem(in, plan.Targets[i], plan.OutputDir != "", parsed, before, after, dlUsed, allowUnchanged)
	}

	totalDownloaded := 0
	for _, item := range items {
		if item.Downloaded > 0 && len(item.SavedFiles) == 0 {
			return DownloadResult{}, &RuntimeError{MsgKey: "runtime_no_saved_subtitle", Reason: "subliminal reported downloads but saved no subtitle file"}
		}
		totalDownloaded += item.Downloaded
	}
	if len(parsed.FailedProviders) > 0 && totalDownloaded == 0 && parsed.Errors == 0 {
		return DownloadResult{}, &ProviderFailedError{
			Providers: parsed.FailedProviders,
			Reason:    "providers failed: " + strings.Join(parsed.FailedProviders, ", "),
		}
	}
	failedProviders := parsed.FailedProviders
	if failedProviders == nil {
		failedProviders = []string{}
	}
	discardedProviders := parsed.DiscardedProviders
	if discardedProviders == nil {
		discardedProviders = []string{}
	}
	return DownloadResult{
		Items:              items,
		TotalCollected:     parsed.Collected,
		TotalIgnored:       parsed.Ignored,
		TotalDownloaded:    totalDownloaded,
		TotalErrors:        parsed.Errors,
		NoProviders:        parsed.NoProviders,
		FailedProviders:    failedProviders,
		DiscardedProviders: discardedProviders,
		ConfigWarnings:     configWarnings,
	}, nil
}

func matchFileItem(
	in InputInfo,
	parsed ParsedDownload,
	before, after map[snapKey]map[string]fileSnap,
	dlUsed, igUsed []bool,
	allowUnchanged bool,
) ItemOutcome {
	item := ItemOutcome{
		Path:       in.Raw,
		Kind:       kindName(in.Kind),
		SavedFiles: []string{},
		Subtitles:  []SubtitleMatch{},
	}
	if errPath := findErroredPath(in, parsed.ErroredPaths); errPath != "" {
		item.Error = &VideoError{Path: errPath, Reason: errPath + " errored"}
		return item
	}
	_, base := filepath.Split(in.Raw)
	for j, dl := range parsed.Downloads {
		if !dlUsed[j] && dl.VideoName == base {
			dlUsed[j] = true
			item.Downloaded = dl.Count
			if len(dl.Subtitles) > 0 {
				item.Subtitles = dl.Subtitles
			}
			break
		}
	}
	for j, ig := range parsed.IgnoredVideos {
		if !igUsed[j] && ig.VideoName == base {
			igUsed[j] = true
			item.Ignored = true
			break
		}
	}
	key := snapKey{dir: in.EffectiveDir, recursive: false}
	item.SavedFiles = diffSubtitleFiles(before[key], after[key], in.Stem, allowUnchanged && item.Downloaded > 0)
	return item
}

func matchDirItem(
	in InputInfo,
	targets []videoTarget,
	sharedOutput bool,
	parsed ParsedDownload,
	before, after map[snapKey]map[string]fileSnap,
	dlUsed []bool,
	allowUnchanged bool,
) ItemOutcome {
	item := ItemOutcome{
		Path:       in.Raw,
		Kind:       kindName(in.Kind),
		SavedFiles: []string{},
		Subtitles:  []SubtitleMatch{},
	}
	key := snapKey{dir: in.EffectiveDir, recursive: !sharedOutput}
	seenSaved := map[string]bool{}
	for j, dl := range parsed.Downloads {
		if dlUsed[j] {
			continue
		}
		if dirHasVideo(targets, in.SourceDir, dl.VideoName) {
			dlUsed[j] = true
			item.Downloaded += dl.Count
			item.Subtitles = append(item.Subtitles, dl.Subtitles...)
			for _, f := range diffSubtitleFiles(before[key], after[key], fileStem(dl.VideoName), allowUnchanged && dl.Count > 0) {
				if !seenSaved[f] {
					seenSaved[f] = true
					item.SavedFiles = append(item.SavedFiles, f)
				}
			}
		}
	}
	slices.Sort(item.SavedFiles)
	if errPath := findErroredPath(in, parsed.ErroredPaths); errPath != "" {
		item.Error = &VideoError{Path: errPath, Reason: errPath + " errored"}
	}
	return item
}

func dirHasVideo(targets []videoTarget, sourceDir, basename string) bool {
	if basename == "" {
		return false
	}
	for _, t := range targets {
		if t.name == basename {
			return true
		}
	}
	found := false
	_ = filepath.WalkDir(sourceDir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || found {
			return nil
		}
		if !d.IsDir() && d.Name() == basename {
			found = true
		}
		return nil
	})
	return found
}

func kindName(kind InputKind) string {
	switch kind {
	case InputDir:
		return "directory"
	case InputVirtual:
		return "name"
	default:
		return "file"
	}
}

func findErroredPath(in InputInfo, errored []string) string {
	for _, ep := range errored {
		if ep == in.Raw {
			return ep
		}
		if in.Kind == InputDir {
			prefix := strings.TrimSuffix(in.Raw, string(os.PathSeparator)) + string(os.PathSeparator)
			if _, under := strings.CutPrefix(ep, prefix); under {
				return ep
			}
			srcPrefix := strings.TrimSuffix(in.SourceDir, string(os.PathSeparator)) + string(os.PathSeparator)
			if _, under := strings.CutPrefix(ep, srcPrefix); under {
				return ep
			}
		}
	}
	return ""
}
