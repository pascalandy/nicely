package client

import (
	"path/filepath"
	"slices"
	"strings"
)

var validProviders = []string{
	"ALL", "addic7ed", "bsplayer", "gestdown", "napiprojekt", "opensubtitles",
	"opensubtitlescom", "opensubtitlescomvip", "opensubtitlesvip",
	"podnapisi", "subtis", "subtitulamos", "tvsubtitles",
}

var validRefiners = []string{"ALL", "hash", "metadata", "omdb", "tmdb", "tvdb"}

var validSubtitleFormats = []string{"srt", "ass", "ssa", "microdvd", "mpl2", "tmp", "vtt"}

var validLanguageFormats = []string{"alpha2", "alpha3", "alpha3b", "alpha3t", "name"}

var validAbsoluteModes = []string{"fallback", "always", "never"}

var validLogLevels = []string{"DEBUG", "INFO", "WARNING", "ERROR", "CRITICAL"}

var validMetadataProviders = []string{"mediainfo", "ffmpeg", "mkvmerge", "enzyme"}

var subtitleExtensions = []string{".srt", ".ass", ".ssa", ".sub", ".mpl", ".txt", ".vtt", ".smi"}

// ValidateLanguages checks IETF language tag shape before invoking subliminal.
func ValidateLanguages(langs []string) error {
	if len(langs) == 0 {
		return &UsageError{Name: "language", HintKey: "language", Reason: "at least one language is required"}
	}
	for _, lang := range langs {
		if !validLanguageTag(lang) {
			return &InvalidLanguageError{Language: lang, Reason: lang + " is not a valid language"}
		}
	}
	return nil
}

func validLanguageTag(tag string) bool {
	if tag == "" {
		return false
	}
	parts := strings.Split(tag, "-")
	if len(parts) > 3 {
		return false
	}
	if !allASCII(parts[0], isLetter) || len(parts[0]) < 2 || len(parts[0]) > 3 {
		return false
	}
	if len(parts) == 1 {
		return true
	}
	idx := 1
	if len(parts[idx]) == 4 && allASCII(parts[idx], isLetter) {
		idx++
		if idx == len(parts) {
			return true
		}
	}
	if idx != len(parts)-1 {
		return false
	}
	region := parts[idx]
	return (len(region) == 2 && allASCII(region, isLetter)) || (len(region) == 3 && allASCII(region, isDigit))
}

// ValidateAge checks subliminal's ordered weeks/days/hours age syntax.
func ValidateAge(age string) error {
	if age == "" {
		return nil
	}
	order := "wdh"
	stage := 0
	i := 0
	for i < len(age) {
		start := i
		for i < len(age) && isDigit(age[i]) {
			i++
		}
		if i == start || i >= len(age) {
			return &UsageError{Name: "age", HintKey: "age", Reason: "invalid age"}
		}
		unit := age[i]
		i++
		pos := strings.IndexByte(order, unit)
		if pos < stage {
			return &UsageError{Name: "age", HintKey: "age", Reason: "invalid age"}
		}
		stage = pos + 1
	}
	return nil
}

// ValidateCategories checks comma-separated unique categories among hi, fo, and n.
func ValidateCategories(cats string) error {
	if cats == "" {
		return nil
	}
	seen := map[string]bool{}
	for item := range strings.SplitSeq(cats, ",") {
		switch item {
		case "hi", "fo", "n":
			if seen[item] {
				return &UsageError{Name: "subtitle-categories", HintKey: "categories", Reason: "duplicate subtitle category"}
			}
			seen[item] = true
		default:
			return &UsageError{Name: "subtitle-categories", HintKey: "categories", Reason: "invalid subtitle category"}
		}
	}
	return nil
}

// ValidateNames enforces subliminal NameResolver static and sed rules.
func ValidateNames(names []string) error {
	if len(names) == 0 {
		return nil
	}
	sedCount := 0
	for _, raw := range names {
		if raw == "" {
			return &UsageError{Name: "name", HintKey: "name", Reason: "name cannot be empty"}
		}
		if isSed, err := parseSedName(raw); err != nil {
			return err
		} else if isSed {
			sedCount++
		}
	}
	if sedCount != len(names) && len(names) > 1 {
		return &UsageError{Name: "name", HintKey: "name", Reason: "static names cannot be mixed with other names"}
	}
	return nil
}

func parseSedName(expr string) (bool, error) {
	if len(expr) < 2 || expr[0] != 's' {
		return false, nil
	}
	delim := expr[1]
	if isLetter(delim) || isDigit(delim) || delim == '\\' || delim == ' ' || delim == '\t' || delim == '\n' || delim == '\r' {
		return false, nil
	}
	segments := splitEscaped(expr[2:], delim)
	if len(segments) != 3 {
		return false, nil
	}
	if segments[0] == "" {
		return true, &UsageError{Name: "name", HintKey: "name", Reason: "sed pattern cannot be empty"}
	}
	for i := range len(segments[2]) {
		if segments[2][i] != 'g' && segments[2][i] != 'i' {
			return true, &UsageError{Name: "name", HintKey: "name", Reason: "unsupported sed flag"}
		}
	}
	return true, nil
}

func splitEscaped(s string, delim byte) []string {
	var parts []string
	var buf strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			if s[i+1] == delim {
				buf.WriteByte(delim)
				i++
				continue
			}
			buf.WriteByte(s[i])
			buf.WriteByte(s[i+1])
			i++
			continue
		}
		if s[i] == delim {
			parts = append(parts, buf.String())
			buf.Reset()
			continue
		}
		buf.WriteByte(s[i])
	}
	parts = append(parts, buf.String())
	return parts
}

func ValidateEnum(name, value, hintKey string, allowed []string) error {
	if value == "" || slices.Contains(allowed, value) {
		return nil
	}
	return &UsageError{Name: name, HintKey: hintKey, Reason: "invalid value for " + name}
}

func ValidateURL(name, value string) error {
	if value == "" {
		return nil
	}
	if _, ok := strings.CutPrefix(value, "http://"); ok {
		return nil
	}
	if _, ok := strings.CutPrefix(value, "https://"); ok {
		return nil
	}
	return &UsageError{Name: name, HintKey: "url", Reason: name + " must start with http:// or https://"}
}

func ValidateIntRange(name, hintKey string, value *int, minVal, maxVal int) error {
	if value == nil {
		return nil
	}
	if *value < minVal || *value > maxVal {
		return &UsageError{Name: name, HintKey: hintKey, Reason: name + " is out of range"}
	}
	return nil
}

func isLetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
func isDigit(b byte) bool  { return b >= '0' && b <= '9' }

func allASCII(s string, pred func(byte) bool) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if !pred(s[i]) {
			return false
		}
	}
	return true
}

func hasSubtitleExtension(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return slices.Contains(subtitleExtensions, ext)
}

func fileStem(path string) string {
	_, base := filepath.Split(path)
	ext := filepath.Ext(base)
	return strings.TrimSuffix(base, ext)
}
