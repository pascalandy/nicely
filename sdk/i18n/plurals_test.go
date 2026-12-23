package i18n

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/text/language"
)

func TestPluralFormsPinnedTwelveLanguages(t *testing.T) {
	cases := []struct {
		tag           string
		required      []string
		optional      []string
		oneIsExactOne bool
	}{
		{"en", []string{"one", "other"}, nil, true},
		{"fr-CA", []string{"one", "other"}, []string{"many"}, false},
		{"es", []string{"one", "other"}, []string{"many"}, true},
		{"pt-BR", []string{"one", "other"}, []string{"many"}, false},
		{"de", []string{"one", "other"}, nil, true},
		{"it", []string{"one", "other"}, []string{"many"}, true},
		{"tr", []string{"one", "other"}, nil, true},
		{"id", []string{"other"}, nil, false},
		{"ru", []string{"one", "few", "many", "other"}, nil, false},
		{"zh-Hans", []string{"other"}, nil, false},
		{"zh-Hant", []string{"other"}, nil, false},
		{"ja", []string{"other"}, nil, false},
		{"ko", []string{"other"}, nil, false},
	}
	for _, tc := range cases {
		spec := PluralForms(language.MustParse(tc.tag))
		if !slices.Equal(spec.Required, tc.required) {
			t.Errorf("%s: required = %v, want %v", tc.tag, spec.Required, tc.required)
		}
		if !slices.Equal(spec.Optional, tc.optional) {
			t.Errorf("%s: optional = %v, want %v", tc.tag, spec.Optional, tc.optional)
		}
		if spec.OneIsExactOne != tc.oneIsExactOne {
			t.Errorf("%s: oneIsExactOne = %v, want %v", tc.tag, spec.OneIsExactOne, tc.oneIsExactOne)
		}
	}
	// External providers may ship other languages without a crash.
	for _, extra := range []string{"ar", "pl", "uk", "nl", "vi", "tlh"} {
		spec := PluralForms(language.MustParse(extra))
		if !slices.Contains(spec.Required, "other") {
			t.Errorf("%s: required %v lacks other", extra, spec.Required)
		}
	}
}

func TestCheckCatalogsPluralForms(t *testing.T) {
	enPlural := "[\"files\"]\ndescription = \"d\"\none = \"{{.Count}} file\"\nother = \"{{.Count}} files\"\n"
	enSingle := "[\"hi\"]\ndescription = \"d\"\nother = \"Hello\"\n"

	// Foreign form refused: one in other-only languages.
	for _, lang := range []string{"id", "zh-Hans", "zh-Hant", "ja", "ko"} {
		fsys := fstest.MapFS{
			"en.toml":      {Data: []byte(enPlural)},
			lang + ".toml": {Data: []byte("[\"files\"]\none = \"{{.Count}} x\"\nother = \"{{.Count}} y\"\n")},
		}
		if err := CheckCatalogs(fsys, ""); err == nil || !strings.Contains(err.Error(), `foreign plural form "one"`) {
			t.Errorf("%s with one form: got %v, want foreign plural form refusal", lang, err)
		}
	}
	// Foreign form refused: few in de.
	deFew := fstest.MapFS{
		"en.toml": {Data: []byte(enPlural)},
		"de.toml": {Data: []byte("[\"files\"]\none = \"{{.Count}} Datei\"\nfew = \"{{.Count}} Dateien\"\nother = \"{{.Count}} Dateien\"\n")},
	}
	if err := CheckCatalogs(deFew, ""); err == nil || !strings.Contains(err.Error(), `foreign plural form "few"`) {
		t.Errorf("de with few form: got %v, want refusal", err)
	}
	// Missing required forms refused: one in fr-CA, few/many in ru.
	frMissingOne := fstest.MapFS{
		"en.toml":    {Data: []byte(enPlural)},
		"fr-CA.toml": {Data: []byte("[\"files\"]\nother = \"{{.Count}} fichiers\"\n")},
	}
	if err := CheckCatalogs(frMissingOne, ""); err == nil || !strings.Contains(err.Error(), `lacks required plural form "one"`) {
		t.Errorf("fr-CA without one: got %v, want refusal", err)
	}
	ruMissingFew := fstest.MapFS{
		"en.toml": {Data: []byte(enPlural)},
		"ru.toml": {Data: []byte("[\"files\"]\none = \"{{.Count}} файл\"\nmany = \"{{.Count}} файлов\"\nother = \"{{.Count}} файла\"\n")},
	}
	if err := CheckCatalogs(ruMissingFew, ""); err == nil || !strings.Contains(err.Error(), `lacks required plural form "few"`) {
		t.Errorf("ru without few: got %v, want refusal", err)
	}
	// Foreign plural form refused when en has only other.
	singularWithOne := fstest.MapFS{
		"en.toml":    {Data: []byte(enSingle)},
		"fr-CA.toml": {Data: []byte("[\"hi\"]\none = \"Salut\"\nother = \"Bonjour\"\n")},
	}
	if err := CheckCatalogs(singularWithOne, ""); err == nil || !strings.Contains(err.Error(), `foreign plural form "one"`) {
		t.Errorf("plural on singular en entry: got %v, want refusal", err)
	}
	// Romance many is accepted when omitted or present.
	for lang, pair := range map[string][2]string{
		"fr-CA": {"{{.Count}} fichier", "{{.Count}} fichiers"},
		"es":    {"{{.Count}} archivo", "{{.Count}} archivos"},
		"it":    {"{{.Count}} elemento", "{{.Count}} elementi"},
		"pt-BR": {"{{.Count}} arquivo", "{{.Count}} arquivos"},
	} {
		omitted := fstest.MapFS{
			"en.toml":      {Data: []byte(enPlural)},
			lang + ".toml": {Data: []byte("[\"files\"]\none = \"" + pair[0] + "\"\nother = \"" + pair[1] + "\"\n")},
		}
		if err := CheckCatalogs(omitted, ""); err != nil {
			t.Errorf("%s omitting many: %v", lang, err)
		}
		present := fstest.MapFS{
			"en.toml":      {Data: []byte(enPlural)},
			lang + ".toml": {Data: []byte("[\"files\"]\none = \"" + pair[0] + "\"\nmany = \"" + pair[1] + "\"\nother = \"" + pair[1] + "\"\n")},
		}
		if err := CheckCatalogs(present, ""); err != nil {
			t.Errorf("%s with many: %v", lang, err)
		}
	}
}

func TestCheckCatalogsLeftInEnglishAndExemptions(t *testing.T) {
	// Untranslated English text is refused.
	untranslated := fstest.MapFS{
		"en.toml":    {Data: []byte("[\"hi\"]\ndescription = \"d\"\nother = \"Show help for a command\"\n")},
		"fr-CA.toml": {Data: []byte("[\"hi\"]\nother = \"Show help for a command\"\n")},
	}
	if err := CheckCatalogs(untranslated, ""); err == nil || !strings.Contains(err.Error(), "left in English") {
		t.Errorf("untranslated English: got %v, want refusal", err)
	}
	// Possessive suffix on a glossary term (JSON's) is still English and refused.
	possessive := fstest.MapFS{
		"en.toml":    {Data: []byte("[\"j\"]\ndescription = \"d\"\nother = \"JSON's\"\n")},
		"fr-CA.toml": {Data: []byte("[\"j\"]\nother = \"JSON's\"\n")},
	}
	if err := CheckCatalogs(possessive, ""); err == nil || !strings.Contains(err.Error(), "left in English") {
		t.Errorf("JSON's left in English: got %v, want refusal", err)
	}
	// Russian many copied from English other is refused.
	ruEnglishMany := fstest.MapFS{
		"en.toml": {Data: []byte("[\"f\"]\ndescription = \"d\"\none = \"{{.Count}} file\"\nother = \"{{.Count}} files\"\n")},
		"ru.toml": {Data: []byte("[\"f\"]\none = \"{{.Count}} файл\"\nfew = \"{{.Count}} файла\"\nmany = \"{{.Count}} files\"\nother = \"{{.Count}} файла\"\n")},
	}
	if err := CheckCatalogs(ruEnglishMany, ""); err == nil || !strings.Contains(err.Error(), "(many) is left in English") {
		t.Errorf("ru many left in English: got %v, want refusal", err)
	}
	// Non-translatable strings and glossary terms pass without an explicit description.
	exempt := fstest.MapFS{
		"en.toml": {Data: []byte(`
["unit"]
description = "d"
one = "{{.N}} ms"
other = "{{.N}} ms"

["tokens"]
description = "d"
other = "{{.Path}}: ` + "`ncly help`" + ` --dry-run <file> JSON PDF 42."

["explicit"]
description = "d"
other = "Provider"
`)},
		"fr-CA.toml": {Data: []byte(`
["unit"]
hash = "sha256-stale-ignored-by-check-catalogs"
one = "{{.N}} ms"
other = "{{.N}} ms"

["tokens"]
other = "{{.Path}}: ` + "`ncly help`" + ` --dry-run <file> JSON PDF 42."

["explicit"]
description = "Same as English: kept per D012"
other = "Provider"
`)},
	}
	if err := CheckCatalogs(exempt, ""); err != nil {
		t.Fatalf("exempt entries and stale hash: got %v, want nil", err)
	}
	ex, err := FindEnglishExceptions(exempt)
	if err != nil {
		t.Fatal(err)
	}
	if len(ex) != 3 {
		t.Fatalf("FindEnglishExceptions returned %d entries (%+v), want 3", len(ex), ex)
	}
}
