package client

import (
	"os"
	"slices"

	"github.com/BurntSushi/toml"
)

var validDefaultConfigKeys = []string{
	"addic7ed", "cache_dir", "debug", "logfile", "logfile_level", "opensubtitles", "opensubtitlescom",
}

var validCacheConfigKeys = []string{
	"clear_subliminal",
}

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

// ValidateConfigFile checks TOML syntax, top-level sections, and known command keys.
func ValidateConfigFile(path string) error {
	if path == "" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return &ConfigInvalidError{Path: path, Reason: err.Error()}
	}
	if !info.Mode().IsRegular() {
		return &ConfigInvalidError{Path: path, Reason: "config path must be a regular file"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return &ConfigInvalidError{Path: path, Reason: err.Error()}
	}
	var parsed map[string]any
	if _, err := toml.Decode(string(data), &parsed); err != nil {
		return &ConfigInvalidError{Path: path, Reason: err.Error()}
	}
	for section, raw := range parsed {
		table, isTable := raw.(map[string]any)
		if !isTable {
			return &ConfigInvalidError{Path: path, Reason: "config section " + section + " must be a table"}
		}
		switch section {
		case "default":
			if err := checkConfigKeys(path, section, table, validDefaultConfigKeys); err != nil {
				return err
			}
		case "cache":
			if err := checkConfigKeys(path, section, table, validCacheConfigKeys); err != nil {
				return err
			}
		case "download":
			if err := checkConfigKeys(path, section, table, validDownloadConfigKeys); err != nil {
				return err
			}
		case "provider", "refiner":
			// Unknown keys under [provider.*] and [refiner.*] emit SUBLIMINAL_CONFIG_WARNING at runtime.
		default:
			return &ConfigInvalidError{Path: path, Reason: "unsupported config section " + section}
		}
	}
	return nil
}

func checkConfigKeys(path, section string, table map[string]any, allowed []string) error {
	for key := range table {
		if !slices.Contains(allowed, key) {
			return &ConfigInvalidError{Path: path, Reason: "unsupported key " + section + "." + key}
		}
	}
	return nil
}
