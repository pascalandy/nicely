package client

import "strconv"

func validateDownloadOptions(req DownloadRequest) error {
	if len(req.Paths) == 0 {
		return &UsageError{Name: "paths", HintKey: "paths", Reason: "at least one path is required"}
	}
	if err := ValidateLanguages(req.Languages); err != nil {
		return err
	}
	for _, p := range req.Providers {
		if err := ValidateEnum("provider", p, "provider", validProviders); err != nil {
			return err
		}
	}
	for _, p := range req.ExtendProviders {
		if err := ValidateEnum("extend-provider", p, "provider", validProviders); err != nil {
			return err
		}
	}
	for _, p := range req.IgnoreProviders {
		if err := ValidateEnum("ignore-provider", p, "provider", validProviders); err != nil {
			return err
		}
	}
	for _, r := range req.Refiners {
		if err := ValidateEnum("refiner", r, "refiner", validRefiners); err != nil {
			return err
		}
	}
	for _, r := range req.ExtendRefiners {
		if err := ValidateEnum("extend-refiner", r, "refiner", validRefiners); err != nil {
			return err
		}
	}
	for _, r := range req.IgnoreRefiners {
		if err := ValidateEnum("ignore-refiner", r, "refiner", validRefiners); err != nil {
			return err
		}
	}
	if err := ValidateAge(req.Age); err != nil {
		return err
	}
	if req.EncodingSet {
		if err := ValidateEncoding(req.Encoding); err != nil {
			return err
		}
	}
	if err := ValidateEnum("subtitle-format", req.SubtitleFormat, "subtitle_format", validSubtitleFormats); err != nil {
		return err
	}
	if err := ValidateEnum("language-format", req.LanguageFormat, "language_format", validLanguageFormats); err != nil {
		return err
	}
	if err := ValidateCategories(req.SubtitleCategories); err != nil {
		return err
	}
	if err := ValidateIntRange("min-score", "min_score", req.MinScore, 0, 100); err != nil {
		return err
	}
	if err := ValidateIntRange("max-workers", "max_workers", req.MaxWorkers, 1, 50); err != nil {
		return err
	}
	if err := ValidateEnum("use-absolute-path", req.UseAbsolutePath, "use_absolute_path", validAbsoluteModes); err != nil {
		return err
	}
	if err := ValidateNames(req.Names); err != nil {
		return err
	}
	if err := ValidateEnum("logfile-level", req.LogfileLevel, "logfile_level", validLogLevels); err != nil {
		return err
	}
	if err := ValidateEnum("metadata-provider", req.MetadataProvider, "metadata_provider", validMetadataProviders); err != nil {
		return err
	}
	if err := ValidateURL("bsplayer-search-url", req.BSPlayerSearchURL); err != nil {
		return err
	}
	if err := ValidateIntRange("opensubtitlescom-max-result-pages", "non_negative", req.OpenSubComMaxPages, 0, 10000); err != nil {
		return err
	}
	if req.Timeout < 0 || req.Timeout > MaxTimeout {
		return &UsageError{Name: "timeout", HintKey: "timeout", Reason: "timeout is out of range"}
	}
	return nil
}

func buildDownloadArgs(req DownloadRequest, plan DownloadPlan) []string {
	var args []string
	if plan.ConfigPath != "" {
		args = append(args, "--config", plan.ConfigPath)
	}
	if plan.CacheDir != "" {
		args = append(args, "--cache-dir", plan.CacheDir)
	}
	if plan.Logfile != "" {
		args = append(args, "--logfile", plan.Logfile)
	}
	if req.LogfileLevel != "" {
		args = append(args, "--logfile-level", req.LogfileLevel)
	}
	if req.MetadataProvider != "" {
		args = append(args, "--refiner.metadata.metadata_provider", req.MetadataProvider)
	}
	if req.Addic7edAllowSearches {
		args = append(args, "--provider.addic7ed.allow_searches", "true")
	}
	if req.BSPlayerSearchURL != "" {
		args = append(args, "--provider.bsplayer.search_url", req.BSPlayerSearchURL)
	}
	if req.OpenSubComMaxPages != nil {
		args = append(args, "--provider.opensubtitlescom.max_result_pages", strconv.Itoa(*req.OpenSubComMaxPages))
	}
	if req.OMDBForce {
		args = append(args, "--refiner.omdb.force", "true")
	}
	if req.TMDBForce {
		args = append(args, "--refiner.tmdb.force", "true")
	}
	if req.TVDBForce {
		args = append(args, "--refiner.tvdb.force", "true")
	}
	args = append(args, "download", "-vv")
	for _, l := range req.Languages {
		args = append(args, "-l", l)
	}
	for _, p := range req.Providers {
		args = append(args, "-p", p)
	}
	for _, p := range req.ExtendProviders {
		args = append(args, "-pp", p)
	}
	for _, p := range req.IgnoreProviders {
		args = append(args, "-P", p)
	}
	for _, r := range req.Refiners {
		args = append(args, "-r", r)
	}
	for _, r := range req.ExtendRefiners {
		args = append(args, "-rr", r)
	}
	for _, r := range req.IgnoreRefiners {
		args = append(args, "-R", r)
	}
	for _, id := range req.IgnoreSubtitles {
		args = append(args, "-I", id)
	}
	if req.Age != "" {
		args = append(args, "-a", req.Age)
	}
	if req.NoUseCtime {
		args = append(args, "--no-use-ctime")
	}
	if plan.OutputDir != "" {
		args = append(args, "-d", plan.OutputDir)
	}
	if req.EncodingSet {
		args = append(args, "-e", req.Encoding)
	}
	if req.SubtitleFormat != "" {
		args = append(args, "-F", req.SubtitleFormat)
	}
	if req.Single {
		args = append(args, "-s")
	}
	if req.Force {
		args = append(args, "--force")
	} else {
		if req.ForceExternalSubtitles {
			args = append(args, "--force-external-subtitles")
		}
		if req.ForceEmbeddedSubtitles {
			args = append(args, "--force-embedded-subtitles")
		}
	}
	if req.SkipWrongFPS {
		args = append(args, "-W")
	}
	if req.SubtitleCategories != "" {
		args = append(args, "-C", req.SubtitleCategories)
	}
	if req.MinScore != nil {
		args = append(args, "-m", strconv.Itoa(*req.MinScore))
	}
	if req.CategorySuffix {
		args = append(args, "--category-suffix")
	}
	if req.LanguageFormat != "" {
		args = append(args, "--language-format", req.LanguageFormat)
	}
	if req.MaxWorkers != nil {
		args = append(args, "-w", strconv.Itoa(*req.MaxWorkers))
	}
	if req.NoArchives {
		args = append(args, "--no-archives")
	}
	if req.UseAbsolutePath != "" {
		args = append(args, "--use-absolute-path", req.UseAbsolutePath)
	}
	for _, n := range req.Names {
		args = append(args, "-n", n)
	}
	args = append(args, "--")
	args = append(args, req.Paths...)
	return args
}

func buildPreflightArgs(req DownloadRequest, plan DownloadPlan, tmpCacheDir string) []string {
	args := make([]string, 0, 24)
	if plan.ConfigPath != "" {
		args = append(args, "--config", plan.ConfigPath)
	}
	args = append(args, "--cache-dir", tmpCacheDir, "--logfile", "")
	if req.LogfileLevel != "" {
		args = append(args, "--logfile-level", req.LogfileLevel)
	}
	args = append(args, "download")
	for _, l := range req.Languages {
		args = append(args, "-l", l)
	}
	for _, p := range req.Providers {
		args = append(args, "-p", p)
	}
	for _, p := range req.ExtendProviders {
		args = append(args, "-pp", p)
	}
	args = append(args, "-P", "ALL")
	for _, r := range req.Refiners {
		args = append(args, "-r", r)
	}
	for _, r := range req.ExtendRefiners {
		args = append(args, "-rr", r)
	}
	args = append(args, "-R", "ALL")
	if req.Age != "" {
		args = append(args, "-a", req.Age)
	}
	if req.SubtitleFormat != "" {
		args = append(args, "-F", req.SubtitleFormat)
	}
	if req.SubtitleCategories != "" {
		args = append(args, "-C", req.SubtitleCategories)
	}
	if req.MinScore != nil {
		args = append(args, "-m", strconv.Itoa(*req.MinScore))
	}
	if req.LanguageFormat != "" {
		args = append(args, "--language-format", req.LanguageFormat)
	}
	if req.MaxWorkers != nil {
		args = append(args, "-w", strconv.Itoa(*req.MaxWorkers))
	}
	if req.UseAbsolutePath != "" {
		args = append(args, "--use-absolute-path", req.UseAbsolutePath)
	}
	for _, n := range req.Names {
		args = append(args, "-n", n)
	}
	args = append(args, "--", "Show.S01E01.mkv")
	return args
}
