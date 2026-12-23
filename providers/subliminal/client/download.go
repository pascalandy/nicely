package client

import (
	"context"
	"os"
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
	Inputs                 []InputInfo
	Targets                [][]videoTarget
	ConfigPath             string
	CacheDir               string
	OutputDir              string
	Logfile                string
	Conflicts              []string
	EffectiveForceExternal bool
	ConditionalBinary      string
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

// PrepareDownload runs deterministic validations, config folding, and conflict checks.
func PrepareDownload(req DownloadRequest) (DownloadPlan, error) {
	if err := validateDownloadOptions(req); err != nil {
		return DownloadPlan{}, err
	}
	cfg, err := LoadEffectiveConfig(req.Config)
	if err != nil {
		return DownloadPlan{}, err
	}
	outDirRaw := req.Directory
	if outDirRaw == "" {
		outDirRaw = cfg.Directory
	}
	var outDir string
	if outDirRaw != "" {
		outDir, err = ValidateOutputDir(outDirRaw)
		if err != nil {
			return DownloadPlan{}, err
		}
	}
	cacheDir, err := resolveEffectiveCacheDir(req.CacheDir, cfg.CacheDir)
	if err != nil {
		return DownloadPlan{}, err
	}
	logfile, err := resolveEffectiveLogfile(req.Logfile, cfg.Logfile)
	if err != nil {
		return DownloadPlan{}, err
	}
	inputs := make([]InputInfo, 0, len(req.Paths))
	targets := make([][]videoTarget, 0, len(req.Paths))
	protected := make([]string, 0, len(req.Paths)+4)
	if cfg.Path != "" {
		protected = append(protected, cfg.Path)
	}
	protected = append(protected, cacheDir+string(os.PathSeparator)+"subliminal.dbm")
	if cacheFiles, cErr := listCacheFiles(cacheDir); cErr == nil {
		protected = append(protected, cacheFiles...)
	}
	for _, p := range req.Paths {
		in, vErr := ValidateInputPath(p, outDir)
		if vErr != nil {
			return DownloadPlan{}, vErr
		}
		vids, tErr := candidateVideos(in)
		if tErr != nil {
			return DownloadPlan{}, tErr
		}
		inputs = append(inputs, in)
		targets = append(targets, vids)
		for _, v := range vids {
			if v.path != "" {
				protected = append(protected, v.path)
			}
		}
	}
	if err := ValidateLogfile(logfile, protected); err != nil {
		return DownloadPlan{}, err
	}
	if logfile != "" {
		protected = append(protected, logfile)
	}
	forceExternal := req.Force || req.ForceExternalSubtitles || cfg.Force || cfg.ForceExternalSubtitles
	conflicts, err := inspectSubtitleConflicts(inputs, targets, protected, outDir, forceExternal)
	if err != nil {
		return DownloadPlan{}, err
	}
	plan := DownloadPlan{
		Inputs:                 inputs,
		Targets:                targets,
		ConfigPath:             cfg.Path,
		CacheDir:               cacheDir,
		OutputDir:              outDir,
		Logfile:                logfile,
		Conflicts:              conflicts,
		EffectiveForceExternal: forceExternal,
	}
	switch req.MetadataProvider {
	case "ffmpeg":
		plan.ConditionalBinary = "ffprobe"
	case "mkvmerge":
		plan.ConditionalBinary = "mkvmerge"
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
		cleanupEmptyNewSubtitles(plan, beforeSnaps)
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
	return buildDownloadResult(plan, parsed, beforeSnaps, afterSnaps, configWarnings, plan.EffectiveForceExternal)
}

func resolveEffectiveCacheDir(explicit, fromCfg string) (string, error) {
	raw := fromCfg
	if explicit != "" {
		expanded, err := expandHomePath(explicit)
		if err != nil {
			return "", &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: err.Error()}
		}
		raw = expanded
	}
	if raw == "" {
		def, err := DefaultCacheDir()
		if err != nil {
			return "", &RuntimeError{MsgKey: "runtime_default_cache_dir", Reason: "cannot determine default cache directory"}
		}
		raw = def
	}
	return ValidateCacheDir(raw)
}

func resolveEffectiveLogfile(explicit, fromCfg string) (string, error) {
	if explicit == "" {
		return fromCfg, nil
	}
	expanded, err := expandHomePath(explicit)
	if err != nil {
		return "", &UsageError{Name: "logfile", HintKey: "logfile", Reason: err.Error()}
	}
	return expanded, nil
}
