package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"golang.org/x/text/language"
)

// CheckCatalogs applies the catalog rules of SDK and Text of a provider in
// contract.md to the catalogs at the top of fsys. A non-empty domain also
// requires every ID to start with the domain and a dot.
func CheckCatalogs(fsys fs.FS, domain string) error {
	findings := checkCatalogs(fsys, domain)
	if len(findings) == 0 {
		return nil
	}
	return errors.New(strings.Join(findings, "\n"))
}

var allowedEnglishKeys = map[string]bool{
	"description": true,
	"leftdelim":   true,
	"rightdelim":  true,
	"zero":        true,
	"one":         true,
	"two":         true,
	"few":         true,
	"many":        true,
	"other":       true,
}

var allowedTranslationKeys = map[string]bool{
	"description": true,
	"hash":        true,
	"leftdelim":   true,
	"rightdelim":  true,
	"zero":        true,
	"one":         true,
	"two":         true,
	"few":         true,
	"many":        true,
	"other":       true,
}

func checkCatalogs(fsys fs.FS, domain string) []string {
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
	return findings
}

func checkEnglishCatalog(fsys fs.FS, domain string) (map[string]parsedEntry, []string) {
	catalog, err := readCatalog(fsys, "en.toml")
	if err != nil {
		return nil, []string{err.Error()}
	}
	var findings []string
	parsed := map[string]parsedEntry{}
	enSpec := PluralForms(language.English)
	for _, id := range slices.Sorted(maps.Keys(catalog)) {
		entry := catalog[id]
		if description, _ := entry["description"].(string); strings.TrimSpace(description) == "" {
			findings = append(findings, fmt.Sprintf("en.toml: %s has no description", id))
		}
		if domain != "" && !strings.HasPrefix(id, domain+".") {
			findings = append(findings, fmt.Sprintf("en.toml: %s does not start with %q", id, domain+"."))
		}
		for key := range entry {
			if !allowedEnglishKeys[key] {
				findings = append(findings, fmt.Sprintf("en.toml: %s has unknown key %q", id, key))
			}
		}
		pe, errs := parseEntry("en.toml", id, entry)
		if len(errs) > 0 {
			findings = append(findings, errs...)
			continue
		}
		if strings.TrimSpace(pe.msg.One) == "" {
			for _, field := range numberFields {
				if pe.formFields["other"][field] {
					findings = append(findings, fmt.Sprintf("en.toml: %s reads .%s in its other form, but has no one form", id, field))
					break
				}
			}
		}
		findings = append(findings, checkPerFormFields("en.toml", id, pe.union, pe.formFields, enSpec)...)
		parsed[id] = pe
	}
	return parsed, findings
}

func checkTranslationCatalog(fsys fs.FS, file string, en map[string]parsedEntry) []string {
	stem := strings.TrimSuffix(file, ".toml")
	tag, ok := ParseCanonicalTag(stem)
	if !ok {
		return []string{fmt.Sprintf("%s: not a valid canonical language tag", file)}
	}
	catalog, err := readCatalog(fsys, file)
	if err != nil {
		return []string{err.Error()}
	}
	spec := PluralForms(tag)
	var findings []string
	for _, id := range slices.Sorted(maps.Keys(catalog)) {
		enEntry, found := en[id]
		if !found {
			findings = append(findings, fmt.Sprintf("%s holds %s, which en.toml lacks", file, id))
			continue
		}
		entry := catalog[id]
		for key := range entry {
			if !allowedTranslationKeys[key] {
				findings = append(findings, fmt.Sprintf("%s: %s has unknown key %q", file, id, key))
			}
		}
		hasSameAsEnglish := false
		if rawDesc, hasDesc := entry["description"]; hasDesc {
			desc, _ := rawDesc.(string)
			if _, valid := ParseSameAsEnglish(desc); valid {
				hasSameAsEnglish = true
			} else {
				findings = append(findings, fmt.Sprintf("%s: %s has a description; descriptions live only in en.toml unless %q", file, id, SameAsEnglishPrefix+"<reason>"))
			}
		}
		pe, errs := parseEntry(file, id, entry)
		if len(errs) > 0 {
			findings = append(findings, errs...)
			continue
		}
		findings = append(findings, checkPluralForms(file, id, entry, pe, enEntry.hasPlural, spec)...)
		findings = append(findings, checkTemplateFields(file, id, enEntry.union, pe, spec)...)
		findings = append(findings, checkLeftInEnglish(file, id, enEntry.forms, pe, hasSameAsEnglish)...)
	}
	return findings
}

func checkPluralForms(file, id string, raw map[string]any, pe parsedEntry, enHasPlural bool, spec PluralSpec) []string {
	var findings []string
	required := []string{"other"}
	var optional []string
	if enHasPlural {
		required = spec.Required
		optional = spec.Optional
	}
	for _, form := range required {
		if strings.TrimSpace(pe.forms.get(form)) == "" {
			findings = append(findings, fmt.Sprintf("%s: %s lacks required plural form %q", file, id, form))
		}
	}
	for _, form := range allPluralForms {
		if _, present := raw[form]; !present {
			continue
		}
		if slices.Contains(required, form) {
			continue
		}
		if slices.Contains(optional, form) {
			if strings.TrimSpace(pe.forms.get(form)) == "" {
				findings = append(findings, fmt.Sprintf("%s: %s has empty plural form %q", file, id, form))
			}
			continue
		}
		findings = append(findings, fmt.Sprintf("%s: %s has foreign plural form %q", file, id, form))
	}
	return findings
}

func checkLeftInEnglish(file, id string, enForms Forms, pe parsedEntry, hasSameAsEnglish bool) []string {
	var findings []string
	anyEqual := false
	for _, form := range allPluralForms {
		val := pe.forms.get(form)
		if val == "" {
			continue
		}
		ref := enForms.get(form)
		if ref == "" {
			ref = enForms.Other
		}
		if val != ref {
			continue
		}
		anyEqual = true
		if hasSameAsEnglish {
			continue
		}
		if translatable, _ := hasTranslatableText(val, pe.msg.LeftDelim, pe.msg.RightDelim); translatable {
			findings = append(findings, fmt.Sprintf("%s: %s (%s) is left in English", file, id, form))
		}
	}
	if hasSameAsEnglish && !anyEqual {
		findings = append(findings, fmt.Sprintf("%s: %s has %q description but differs from English", file, id, SameAsEnglishPrefix+"..."))
	}
	return findings
}

func readCatalog(fsys fs.FS, file string) (map[string]map[string]any, error) {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	var catalog map[string]map[string]any
	if err := toml.Unmarshal(data, &catalog); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return catalog, nil
}
