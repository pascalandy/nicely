package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
)

// CheckRelease checks that every translation in ReleasedTranslations is
// present, valid, complete, and fresh in fsys. It returns every finding.
func CheckRelease(fsys fs.FS, domain string) []string {
	return CheckReleaseLanguages(fsys, domain, ReleasedTranslations())
}

// CheckReleaseLanguages checks that every language in langs is present, valid,
// complete, and fresh in fsys, and that every catalog file passes
// CheckCatalogs. It returns every finding, never stopping at the first.
func CheckReleaseLanguages(fsys fs.FS, domain string, langs []string) []string {
	enParsed, findings := checkEnglishCatalog(fsys, domain)
	if enParsed == nil {
		return findings
	}
	files, err := fs.Glob(fsys, "*.toml")
	if err != nil {
		return append(findings, err.Error())
	}
	slices.Sort(files)
	for _, file := range files {
		if file == "en.toml" {
			continue
		}
		findings = append(findings, checkTranslationCatalog(fsys, file, enParsed)...)
	}
	ids := slices.Sorted(maps.Keys(enParsed))
	hashes := make(map[string]string, len(ids))
	for _, id := range ids {
		hashes[id] = Hash(enParsed[id].forms)
	}
	for _, lang := range langs {
		file := lang + ".toml"
		if _, err := fs.Stat(fsys, file); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				findings = append(findings, fmt.Sprintf("%s: missing language catalog", file))
				continue
			}
			findings = append(findings, fmt.Sprintf("%s: %v", file, err))
			continue
		}
		catalog, err := readCatalog(fsys, file)
		if err != nil {
			// Syntax and read errors were already reported by checkTranslationCatalog.
			continue
		}
		for _, id := range ids {
			entry, ok := catalog[id]
			if !ok {
				findings = append(findings, fmt.Sprintf("%s: %s: missing translation", file, id))
				continue
			}
			gotHash, _ := entry["hash"].(string)
			if gotHash == "" {
				findings = append(findings, fmt.Sprintf("%s: %s: stale translation (missing hash)", file, id))
			} else if gotHash != hashes[id] {
				findings = append(findings, fmt.Sprintf("%s: %s: stale translation (English text changed)", file, id))
			}
		}
	}
	return findings
}
