package client

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type DownloadRequest struct {
	Paths                  []string
	Languages              []string
	Providers              []string
	ExtendProviders        []string
	IgnoreProviders        []string
	Refiners               []string
	ExtendRefiners         []string
	IgnoreRefiners         []string
	IgnoreSubtitles        []string
	Age                    string
	NoUseCtime             bool
	Directory              string
	Encoding               string
	EncodingSet            bool
	SubtitleFormat         string
	Single                 bool
	ForceExternalSubtitles bool
	ForceEmbeddedSubtitles bool
	Force                  bool
	SkipWrongFPS           bool
	SubtitleCategories     string
	MinScore               *int
	CategorySuffix         bool
	LanguageFormat         string
	MaxWorkers             *int
	NoArchives             bool
	UseAbsolutePath        string
	Names                  []string
	Config                 string
	CacheDir               string
	Logfile                string
	LogfileLevel           string
	MetadataProvider       string
	Addic7edAllowSearches  bool
	BSPlayerSearchURL      string
	OpenSubComMaxPages     *int
	OMDBForce              bool
	TMDBForce              bool
	TVDBForce              bool
	Timeout                time.Duration
}

type DownloadPlan struct {
	Inputs            []InputInfo
	CacheDir          string
	OutputDir         string
	Conflicts         []string
	ConditionalBinary string
}

type ItemOutcome struct {
	Path       string
	Kind       string
	Downloaded int
	Ignored    bool
	SavedFiles []string
	Subtitles  []SubtitleMatch
	Error      error
}

type DownloadResult struct {
	Items              []ItemOutcome
	TotalCollected     int
	TotalIgnored       int
	TotalDownloaded    int
	TotalErrors        int
	NoProviders        bool
	FailedProviders    []string
	DiscardedProviders []string
	ConfigWarnings     []string
}

// PrepareDownload runs all deterministic validations and conflict checks before execution or dry run.
func PrepareDownload(req DownloadRequest) (DownloadPlan, error) {
	if err := validateDownloadOptions(req); err != nil {
		return DownloadPlan{}, err
	}
	var outDir string
	if req.Directory != "" {
		var err error
		outDir, err = ValidateOutputDir(req.Directory)
		if err != nil {
			return DownloadPlan{}, err
		}
	}
	cacheDir := req.CacheDir
	if cacheDir != "" {
		var err error
		cacheDir, err = ValidateCacheDir(cacheDir)
		if err != nil {
			return DownloadPlan{}, err
		}
	}
	inputs := make([]InputInfo, 0, len(req.Paths))
	protected := make([]string, 0, len(req.Paths)+1)
	if req.Config != "" {
		protected = append(protected, req.Config)
	}
	for _, p := range req.Paths {
		in, err := ValidateInputPath(p, outDir)
		if err != nil {
			return DownloadPlan{}, err
		}
		inputs = append(inputs, in)
		if in.Kind == InputFile {
			protected = append(protected, in.Raw)
		}
	}
	if err := ValidateLogfile(req.Logfile, protected); err != nil {
		return DownloadPlan{}, err
	}
	conflicts, err := InspectSubtitleConflicts(inputs, req)
	if err != nil {
		return DownloadPlan{}, err
	}
	plan := DownloadPlan{
		Inputs:    inputs,
		CacheDir:  cacheDir,
		OutputDir: outDir,
		Conflicts: conflicts,
	}
	if req.MetadataProvider == "ffmpeg" || req.MetadataProvider == "mkvmerge" {
		plan.ConditionalBinary = req.MetadataProvider
	}
	return plan, nil
}

// Download runs subliminal download, parses its output, and verifies saved files on disk.
func (c *Client) Download(ctx context.Context, req DownloadRequest) (DownloadResult, error) {
	plan, err := PrepareDownload(req)
	if err != nil {
		return DownloadResult{}, err
	}
	beforeSnaps, err := snapshotAllDirs(plan)
	if err != nil {
		return DownloadResult{}, err
	}
	args := buildDownloadArgs(req, plan)
	firstInput := ""
	if len(req.Paths) == 1 {
		firstInput = req.Paths[0]
	}
	raw, configWarnings, err := c.invoke(ctx, args, req.Timeout, firstInput)
	if err != nil {
		return DownloadResult{}, err
	}
	parsed, err := ParseDownloadOutput(raw.stdout)
	if err != nil {
		return DownloadResult{}, err
	}
	afterSnaps, err := snapshotAllDirs(plan)
	if err != nil {
		return DownloadResult{}, err
	}
	allowUnchanged := req.Force || req.ForceExternalSubtitles
	return buildDownloadResult(plan, parsed, beforeSnaps, afterSnaps, configWarnings, allowUnchanged)
}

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
	totalDownloaded := 0

	for i, in := range plan.Inputs {
		item := ItemOutcome{
			Path:       in.Raw,
			Kind:       kindName(in.Kind),
			SavedFiles: []string{},
			Subtitles:  []SubtitleMatch{},
		}
		if errPath := findErroredPath(in, parsed.ErroredPaths); errPath != "" {
			item.Error = &VideoError{Path: errPath, Reason: errPath + " errored"}
			items[i] = item
			continue
		}
		key := snapKey{dir: in.EffectiveDir, recursive: in.Kind == InputDir && plan.OutputDir == ""}
		if in.Kind == InputDir {
			for j, dl := range parsed.Downloads {
				if dlUsed[j] {
					continue
				}
				if dirContainsName(in.SourceDir, dl.VideoName) {
					dlUsed[j] = true
					item.Downloaded += dl.Count
					item.Subtitles = append(item.Subtitles, dl.Subtitles...)
				}
			}
			item.SavedFiles = diffSubtitleFiles(before[key], after[key], "", allowUnchanged && item.Downloaded > 0)
		} else {
			_, base := filepath.Split(in.Raw)
			for j, dl := range parsed.Downloads {
				if !dlUsed[j] && dl.VideoName == base {
					dlUsed[j] = true
					item.Downloaded = dl.Count
					item.Subtitles = dl.Subtitles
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
			item.SavedFiles = diffSubtitleFiles(before[key], after[key], in.Stem, allowUnchanged && item.Downloaded > 0)
		}
		if item.Downloaded > 0 && len(item.SavedFiles) == 0 {
			return DownloadResult{}, &RuntimeError{Reason: "subliminal reported downloads but saved no subtitle file"}
		}
		totalDownloaded += item.Downloaded
		items[i] = item
	}

	if len(parsed.FailedProviders) > 0 && totalDownloaded == 0 && parsed.Errors == 0 {
		return DownloadResult{}, &ProviderFailedError{
			Providers: parsed.FailedProviders,
			Reason:    "providers failed: " + strings.Join(parsed.FailedProviders, ", "),
		}
	}

	return DownloadResult{
		Items:              items,
		TotalCollected:     parsed.Collected,
		TotalIgnored:       parsed.Ignored,
		TotalDownloaded:    totalDownloaded,
		TotalErrors:        parsed.Errors,
		NoProviders:        parsed.NoProviders,
		FailedProviders:    parsed.FailedProviders,
		DiscardedProviders: parsed.DiscardedProviders,
		ConfigWarnings:     configWarnings,
	}, nil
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

func dirContainsName(dir, basename string) bool {
	if basename == "" {
		return false
	}
	found := false
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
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
