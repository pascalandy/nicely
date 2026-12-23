package client

import "slices"

var validDownloadConfigKeys = []string{
	"age", "archives", "category_suffix", "directory", "encoding",
	"extend_provider", "extend_refiner", "force", "force_embedded_subtitles",
	"force_external_subtitles", "foreign_only", "hearing_impaired",
	"ignore_provider", "ignore_refiner", "ignore_subtitles", "language",
	"language_format", "language_type_suffix", "max_workers", "min_score",
	"name", "path", "provider", "refiner", "single", "skip_wrong_fps",
	"subtitle_categories", "subtitle_format", "use_absolute_path",
	"use_ctime", "verbose",
}

func parseDownloadConfig(path string, table map[string]any, cfg *LoadedConfig) error {
	if err := checkConfigKeys(path, "download", table, validDownloadConfigKeys); err != nil {
		return err
	}
	for key, val := range table {
		if err := applyDownloadConfigKey(path, key, val, cfg); err != nil {
			return err
		}
	}
	return nil
}

func applyDownloadConfigKey(path, key string, val any, cfg *LoadedConfig) error {
	switch key {
	case "directory":
		s, err := cfgString(path, "download.directory", val)
		if err != nil {
			return err
		}
		expanded, err := expandHomePath(s)
		if err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
		}
		cfg.Directory = expanded
	case "force":
		b, err := cfgBool(path, "download.force", val)
		if err != nil {
			return err
		}
		cfg.Force = b
	case "force_external_subtitles":
		b, err := cfgBool(path, "download.force_external_subtitles", val)
		if err != nil {
			return err
		}
		cfg.ForceExternalSubtitles = b
	case "force_embedded_subtitles", "single", "skip_wrong_fps", "category_suffix", "archives", "use_ctime", "language_type_suffix":
		_, err := cfgBool(path, "download."+key, val)
		return err
	case "age":
		s, err := cfgString(path, "download.age", val)
		if err != nil {
			return err
		}
		if err := ValidateAge(s); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.age", Reason: "invalid download.age"}
		}
	case "subtitle_format":
		s, err := cfgString(path, "download.subtitle_format", val)
		if err != nil {
			return err
		}
		if err := ValidateEnum("subtitle-format", s, "subtitle_format", validSubtitleFormats); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.subtitle_format", Reason: "invalid download.subtitle_format"}
		}
	case "language_format":
		s, err := cfgString(path, "download.language_format", val)
		if err != nil {
			return err
		}
		if err := ValidateEnum("language-format", s, "language_format", validLanguageFormats); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.language_format", Reason: "invalid download.language_format"}
		}
	case "use_absolute_path":
		s, err := cfgString(path, "download.use_absolute_path", val)
		if err != nil {
			return err
		}
		if err := ValidateEnum("use-absolute-path", s, "use_absolute_path", validAbsoluteModes); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.use_absolute_path", Reason: "invalid download.use_absolute_path"}
		}
	case "subtitle_categories":
		s, err := cfgString(path, "download.subtitle_categories", val)
		if err != nil {
			return err
		}
		if err := ValidateCategories(s); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.subtitle_categories", Reason: "invalid download.subtitle_categories"}
		}
	case "min_score":
		n, err := cfgInt(path, "download.min_score", val)
		if err != nil {
			return err
		}
		if n < 0 || n > 100 {
			return &ConfigInvalidError{Path: path, MsgKey: "config_min_score_range", Reason: "download.min_score must be between 0 and 100"}
		}
	case "max_workers":
		n, err := cfgInt(path, "download.max_workers", val)
		if err != nil {
			return err
		}
		if n < 1 || n > 50 {
			return &ConfigInvalidError{Path: path, MsgKey: "config_max_workers_range", Reason: "download.max_workers must be between 1 and 50"}
		}
	case "verbose":
		n, err := cfgInt(path, "download.verbose", val)
		if err != nil {
			return err
		}
		if n < 0 {
			return &ConfigInvalidError{Path: path, MsgKey: "config_verbose_non_negative", Reason: "download.verbose must be non-negative"}
		}
	case "language":
		list, err := cfgStringSlice(path, "download.language", val)
		if err != nil {
			return err
		}
		if len(list) > 0 {
			if err := ValidateLanguages(list); err != nil {
				return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.language", Reason: "invalid download.language"}
			}
		}
	case "provider", "extend_provider", "ignore_provider":
		list, err := cfgStringSlice(path, "download."+key, val)
		if err != nil {
			return err
		}
		for _, p := range list {
			if !slices.Contains(validProviders, p) {
				return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download." + key, Reason: "invalid download." + key}
			}
		}
	case "refiner", "extend_refiner", "ignore_refiner":
		list, err := cfgStringSlice(path, "download."+key, val)
		if err != nil {
			return err
		}
		for _, r := range list {
			if !slices.Contains(validRefiners, r) {
				return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download." + key, Reason: "invalid download." + key}
			}
		}
	case "name":
		list, err := cfgStringSlice(path, "download.name", val)
		if err != nil {
			return err
		}
		if err := ValidateNames(list); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.name", Reason: "invalid download.name"}
		}
	case "encoding":
		s, err := cfgString(path, "download.encoding", val)
		if err != nil {
			return err
		}
		if err := ValidateEncoding(s); err != nil {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "download.encoding", Reason: "invalid download.encoding"}
		}
	case "ignore_subtitles", "path":
		_, err := cfgStringSlice(path, "download."+key, val)
		return err
	}
	return nil
}
