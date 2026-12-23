package client

import (
	"errors"
	"os"
	"os/user"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type LoadedConfig struct {
	Path                   string
	Exists                 bool
	CacheDir               string
	Logfile                string
	Directory              string
	Force                  bool
	ForceExternalSubtitles bool
}

var validDefaultConfigKeys = []string{
	"addic7ed", "cache_dir", "debug", "logfile", "logfile_level", "opensubtitles", "opensubtitlescom",
}

var validCacheConfigKeys = []string{
	"clear_subliminal",
}

// ValidateConfigFile checks TOML syntax, sections, keys, and typed values.
func ValidateConfigFile(path string) error {
	if path == "" {
		return nil
	}
	_, err := loadConfigFile(path)
	return err
}

// LoadEffectiveConfig loads explicit --config or an existing default config file.
func LoadEffectiveConfig(explicit string) (LoadedConfig, error) {
	if explicit != "" {
		expanded, err := expandHomePath(explicit)
		if err != nil {
			return LoadedConfig{}, &ConfigInvalidError{Path: explicit, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
		}
		return loadConfigFile(expanded)
	}
	implicit := DefaultConfigPath()
	if implicit == "" {
		return LoadedConfig{}, nil
	}
	expanded, err := expandHomePath(implicit)
	if err != nil {
		return LoadedConfig{}, &ConfigInvalidError{Path: implicit, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
	}
	if _, err := os.Stat(expanded); errors.Is(err, os.ErrNotExist) {
		return LoadedConfig{Path: expanded}, nil
	}
	return loadConfigFile(expanded)
}

func mapConfigReadError(path string, err error) *ConfigInvalidError {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return &ConfigInvalidError{Path: path, MsgKey: "config_not_found", Reason: err.Error()}
	case errors.Is(err, os.ErrPermission):
		return &ConfigInvalidError{Path: path, MsgKey: "config_permission", Reason: err.Error()}
	default:
		return &ConfigInvalidError{Path: path, MsgKey: "config_read_failed", OutsideErr: err, Reason: err.Error()}
	}
}

func loadConfigFile(path string) (LoadedConfig, error) {
	expanded, err := expandHomePath(path)
	if err != nil {
		return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
	}
	path = expanded
	info, err := os.Stat(path)
	if err != nil {
		return LoadedConfig{}, mapConfigReadError(path, err)
	}
	if !info.Mode().IsRegular() {
		return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_not_regular", Reason: "config path must be a regular file"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return LoadedConfig{}, mapConfigReadError(path, err)
	}
	var parsed map[string]any
	if _, err := toml.Decode(string(data), &parsed); err != nil {
		return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_toml_invalid", OutsideErr: err, Reason: err.Error()}
	}
	cfg := LoadedConfig{Path: path, Exists: true}
	for section, raw := range parsed {
		table, isTable := raw.(map[string]any)
		if !isTable {
			return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_section_table", Key: section, Reason: "config section " + section + " must be a table"}
		}
		switch section {
		case "default":
			if err := parseDefaultConfig(path, table, &cfg); err != nil {
				return LoadedConfig{}, err
			}
		case "cache":
			if err := parseCacheConfig(path, table); err != nil {
				return LoadedConfig{}, err
			}
		case "download":
			if err := parseDownloadConfig(path, table, &cfg); err != nil {
				return LoadedConfig{}, err
			}
		case "provider", "refiner":
			for plugin, sub := range table {
				if _, ok := sub.(map[string]any); !ok {
					return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_section_table", Key: section + "." + plugin, Reason: section + "." + plugin + " must be a table"}
				}
			}
		default:
			return LoadedConfig{}, &ConfigInvalidError{Path: path, MsgKey: "config_section_unsupported", Key: section, Reason: "unsupported config section " + section}
		}
	}
	return cfg, nil
}

func parseDefaultConfig(path string, table map[string]any, cfg *LoadedConfig) error {
	if err := checkConfigKeys(path, "default", table, validDefaultConfigKeys); err != nil {
		return err
	}
	for key, val := range table {
		switch key {
		case "cache_dir":
			s, err := cfgString(path, "default.cache_dir", val)
			if err != nil {
				return err
			}
			expanded, err := expandHomePath(s)
			if err != nil {
				return &ConfigInvalidError{Path: path, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
			}
			cfg.CacheDir = expanded
		case "logfile":
			s, err := cfgString(path, "default.logfile", val)
			if err != nil {
				return err
			}
			expanded, err := expandHomePath(s)
			if err != nil {
				return &ConfigInvalidError{Path: path, MsgKey: "config_home_dir", OutsideErr: err, Reason: err.Error()}
			}
			cfg.Logfile = expanded
		case "logfile_level":
			s, err := cfgString(path, "default.logfile_level", val)
			if err != nil {
				return err
			}
			if !slices.Contains(validLogLevels, s) {
				return &ConfigInvalidError{Path: path, MsgKey: "config_key_invalid", Key: "default.logfile_level", Reason: "invalid default.logfile_level"}
			}
		case "debug":
			if _, err := cfgBool(path, "default.debug", val); err != nil {
				return err
			}
		case "addic7ed", "opensubtitles", "opensubtitlescom":
			if _, err := cfgStringSlice(path, "default."+key, val); err != nil {
				return err
			}
		}
	}
	return nil
}

func parseCacheConfig(path string, table map[string]any) error {
	if err := checkConfigKeys(path, "cache", table, validCacheConfigKeys); err != nil {
		return err
	}
	if val, ok := table["clear_subliminal"]; ok {
		if _, err := cfgBool(path, "cache.clear_subliminal", val); err != nil {
			return err
		}
	}
	return nil
}

func checkConfigKeys(path, section string, table map[string]any, allowed []string) error {
	for key := range table {
		if !slices.Contains(allowed, key) {
			return &ConfigInvalidError{Path: path, MsgKey: "config_key_unsupported", Key: section + "." + key, Reason: "unsupported key " + section + "." + key}
		}
	}
	return nil
}

func cfgString(path, key string, val any) (string, error) {
	s, ok := val.(string)
	if !ok {
		return "", &ConfigInvalidError{Path: path, MsgKey: "config_key_string", Key: key, Reason: key + " must be a string"}
	}
	return s, nil
}

func cfgBool(path, key string, val any) (bool, error) {
	b, ok := val.(bool)
	if !ok {
		return false, &ConfigInvalidError{Path: path, MsgKey: "config_key_bool", Key: key, Reason: key + " must be a boolean"}
	}
	return b, nil
}

func cfgInt(path, key string, val any) (int, error) {
	n, ok := val.(int64)
	if !ok {
		return 0, &ConfigInvalidError{Path: path, MsgKey: "config_key_int", Key: key, Reason: key + " must be an integer"}
	}
	return int(n), nil
}

func cfgStringSlice(path, key string, val any) ([]string, error) {
	if s, ok := val.(string); ok {
		return []string{s}, nil
	}
	items, ok := val.([]any)
	if !ok {
		return nil, &ConfigInvalidError{Path: path, MsgKey: "config_key_string_list", Key: key, Reason: key + " must be a string or array of strings"}
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, &ConfigInvalidError{Path: path, MsgKey: "config_key_string_entries", Key: key, Reason: key + " entries must be strings"}
		}
		out = append(out, s)
	}
	return out, nil
}

func expandHomePath(raw string) (string, error) {
	if raw == "" || raw[0] != '~' {
		return raw, nil
	}
	if raw == "~" {
		return os.UserHomeDir()
	}
	if rest, ok := strings.CutPrefix(raw, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return home + string(os.PathSeparator) + rest, nil
	}
	name, rest, hasSlash := strings.Cut(raw[1:], "/")
	u, err := user.Lookup(name)
	if err != nil {
		return raw, nil
	}
	if !hasSlash {
		return u.HomeDir, nil
	}
	return u.HomeDir + string(os.PathSeparator) + rest, nil
}
