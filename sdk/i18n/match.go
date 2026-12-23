package i18n

import (
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// Match picks the catalog for a language setting, such as fr-CA, fr, or the
// POSIX form fr_CA.UTF-8. A match stays within the same language and script;
// a setting with no close catalog, including C and POSIX, gets English. The
// pseudo-locale needs an exact request, so en-GB never selects it.
func (c *Catalogs) Match(setting string) language.Tag {
	tag, err := parseSetting(setting)
	if err != nil || tag == language.Und {
		return language.English
	}
	if tag == Pseudo {
		return Pseudo
	}
	return matchTag(c.tags, tag)
}

// Requested returns the language that a setting requests, as a tag, such as
// fr-CA for fr_CA.UTF-8, whether or not a catalog speaks it. A setting that
// names no known language, including C and POSIX, requests en.
func Requested(setting string) string {
	tag, err := parseSetting(setting)
	if err != nil || tag == language.Und {
		return language.English.String()
	}
	return tag.String()
}

// IsLanguage reports whether ncly accepts a language setting, with or
// without a catalog. It accepts a known tag such as de, its POSIX form such
// as fr_CA.UTF-8, C, and POSIX. It refuses an unknown language, such as xx-YY.
func IsLanguage(setting string) bool {
	if posix := withoutEncoding(setting); posix == "C" || posix == "POSIX" {
		return true
	}
	_, err := parseSetting(setting)
	return err == nil
}

// ParseCanonicalTag parses stem as a canonical BCP 47 language tag. It rejects
// non-canonical spelling such as fr_CA or deprecated codes such as in, as well
// as und and the pseudo-locale en-XA.
func ParseCanonicalTag(stem string) (language.Tag, bool) {
	if stem == "" || strings.Contains(stem, "_") {
		return language.Und, false
	}
	tag, err := language.All.Parse(stem)
	if err != nil || tag == language.Und || tag == Pseudo || tag.String() != stem {
		return language.Und, false
	}
	return tag, true
}

// matchTag picks the closest tag in available that shares both the base
// language and the script of want. It returns English when none matches.
func matchTag(available []language.Tag, want language.Tag) language.Tag {
	wantBase, _ := want.Base()
	wantScript, _ := want.Script()
	var family []language.Tag
	for _, cand := range available {
		base, _ := cand.Base()
		script, _ := cand.Script()
		if base == wantBase && script == wantScript {
			family = append(family, cand)
		}
	}
	if len(family) == 0 {
		return language.English
	}
	if slices.Contains(family, want) {
		return want
	}
	if len(family) == 1 {
		return family[0]
	}
	_, idx, conf := language.NewMatcher(family).Match(want)
	if conf == language.No {
		return family[0]
	}
	return family[idx]
}

// parseSetting reads a language setting as a tag, without the encoding and
// the modifier of the POSIX form.
func parseSetting(setting string) (language.Tag, error) {
	return language.Parse(strings.ReplaceAll(withoutEncoding(setting), "_", "-"))
}

func withoutEncoding(setting string) string {
	setting, _, _ = strings.Cut(setting, ".")
	setting, _, _ = strings.Cut(setting, "@")
	return setting
}

// parseCatalogFilename extracts a non-English, non-pseudo tag from a catalog
// filename without reading the file.
func parseCatalogFilename(name string) (language.Tag, bool) {
	stem, ok := strings.CutSuffix(name, ".toml")
	if !ok || stem == "" || stem == "en" {
		return language.Und, false
	}
	tag, err := language.Parse(strings.ReplaceAll(stem, "_", "-"))
	if err != nil || tag == language.Und || tag == language.English || tag == Pseudo {
		return language.Und, false
	}
	return tag, true
}
