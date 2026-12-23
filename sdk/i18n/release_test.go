package i18n

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestHashCoversPluralFormsNotDescription(t *testing.T) {
	a := Hash(Forms{One: "{{.Count}} file", Other: "{{.Count}} files"})
	b := Hash(Forms{One: "{{.Count}} file", Other: "{{.Count}} files"})
	if a != b || !strings.HasPrefix(a, "sha256-") {
		t.Fatalf("Hash not deterministic or missing prefix: %q vs %q", a, b)
	}
	c := Hash(Forms{One: "{{.Count}} item", Other: "{{.Count}} files"})
	if a == c {
		t.Errorf("changing one form kept the same hash %q", a)
	}
	d := Hash(Forms{One: "{{.Count}} file", Other: "{{.Count}} items"})
	if a == d {
		t.Errorf("changing other form kept the same hash %q", a)
	}
	e := Hash(Forms{Zero: "No files", One: "{{.Count}} file", Other: "{{.Count}} files"})
	if a == e {
		t.Errorf("adding zero form kept the same hash %q", a)
	}
}

func TestReleasedTranslationsAreCanonicalAndComplete(t *testing.T) {
	got := ReleasedTranslations()
	want := []string{"fr-CA", "es", "pt-BR", "de", "it", "tr", "id", "ru", "zh-Hans", "zh-Hant", "ja", "ko"}
	if len(got) != len(want) {
		t.Fatalf("ReleasedTranslations = %v, want %v", got, want)
	}
	for i, lang := range want {
		if got[i] != lang {
			t.Errorf("index %d: got %q, want %q", i, got[i], lang)
		}
		if _, ok := ParseCanonicalTag(lang); !ok {
			t.Errorf("released tag %q is not canonical", lang)
		}
	}
}

func fullReleaseFS() fstest.MapFS {
	enHash := Hash(Forms{Other: "Hello"})
	fsys := fstest.MapFS{
		"en.toml": {Data: []byte("[\"hi\"]\ndescription = \"Greeting\"\nother = \"Hello\"\n")},
	}
	translations := map[string]string{
		"fr-CA":   "Bonjour",
		"es":      "Hola",
		"pt-BR":   "Olá",
		"de":      "Hallo",
		"it":      "Ciao",
		"tr":      "Merhaba",
		"id":      "Halo",
		"ru":      "Привет",
		"zh-Hans": "你好",
		"zh-Hant": "你好",
		"ja":      "こんにちは",
		"ko":      "안녕하세요",
	}
	for lang, text := range translations {
		fsys[lang+".toml"] = &fstest.MapFile{
			Data: []byte("[\"hi\"]\nhash = \"" + enHash + "\"\nother = \"" + text + "\"\n"),
		}
	}
	return fsys
}

func TestCheckReleasePassesWhenCompleteAndFresh(t *testing.T) {
	if findings := CheckRelease(fullReleaseFS(), ""); len(findings) != 0 {
		t.Fatalf("complete fresh catalogs failed release gate: %v", findings)
	}
}

func TestCheckReleaseRefusesAbsentLanguage(t *testing.T) {
	fsys := fullReleaseFS()
	delete(fsys, "ja.toml")
	findings := CheckRelease(fsys, "")
	if len(findings) != 1 || !strings.Contains(findings[0], "ja.toml: missing language catalog") {
		t.Fatalf("absent language: got %v, want ja.toml missing", findings)
	}
}

func TestCheckReleaseRefusesMissingTranslation(t *testing.T) {
	fsys := fullReleaseFS()
	fsys["de.toml"] = &fstest.MapFile{Data: []byte("")}
	findings := CheckRelease(fsys, "")
	if len(findings) != 1 || !strings.Contains(findings[0], "de.toml: hi: missing translation") {
		t.Fatalf("missing translation: got %v, want de.toml hi missing", findings)
	}
}

func TestCheckReleaseRefusesStaleTranslationMissingHash(t *testing.T) {
	fsys := fullReleaseFS()
	fsys["es.toml"] = &fstest.MapFile{Data: []byte("[\"hi\"]\nother = \"Hola\"\n")}
	findings := CheckRelease(fsys, "")
	if len(findings) != 1 || !strings.Contains(findings[0], "es.toml: hi: stale translation (missing hash)") {
		t.Fatalf("missing hash: got %v, want stale missing hash", findings)
	}
}

func TestCheckReleaseRefusesStaleTranslationChangedEnglish(t *testing.T) {
	fsys := fullReleaseFS()
	fsys["fr-CA.toml"] = &fstest.MapFile{Data: []byte("[\"hi\"]\nhash = \"sha256-old\"\nother = \"Bonjour\"\n")}
	findings := CheckRelease(fsys, "")
	if len(findings) != 1 || !strings.Contains(findings[0], "fr-CA.toml: hi: stale translation (English text changed)") {
		t.Fatalf("changed hash: got %v, want stale hash mismatch", findings)
	}
}

func TestCheckReleaseListsEveryFinding(t *testing.T) {
	fsys := fullReleaseFS()
	delete(fsys, "ja.toml")
	delete(fsys, "ko.toml")
	fsys["de.toml"] = &fstest.MapFile{Data: []byte("")}
	fsys["fr-CA.toml"] = &fstest.MapFile{Data: []byte("[\"hi\"]\nother = \"Bonjour\"\n")}
	findings := CheckRelease(fsys, "")
	joined := strings.Join(findings, "\n")
	for _, want := range []string{
		"ja.toml: missing language catalog",
		"ko.toml: missing language catalog",
		"de.toml: hi: missing translation",
		"fr-CA.toml: hi: stale translation (missing hash)",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("findings missing %q:\n%s", want, joined)
		}
	}
	if len(findings) != 4 {
		t.Errorf("got %d findings, want 4:\n%s", len(findings), joined)
	}
}
