package i18n

import (
	"testing"
	"testing/fstest"
)

func allTwelveCatalogs(t *testing.T) *Catalogs {
	t.Helper()
	fsys := fstest.MapFS{
		"en.toml": {Data: []byte("[\"hello\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
	}
	for _, lang := range []string{"fr-CA", "es", "pt-BR", "de", "it", "tr", "id", "ru", "zh-Hans", "zh-Hant", "ja", "ko"} {
		fsys[lang+".toml"] = &fstest.MapFile{Data: []byte("[\"hello\"]\nother = \"Hi " + lang + "\"\n")}
	}
	c, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMatchAllTwelveLanguages(t *testing.T) {
	c := allTwelveCatalogs(t)
	cases := []struct {
		setting string
		want    string
	}{
		// English and pseudo-locale.
		{"en", "en"},
		{"en-US", "en"},
		{"en_US.UTF-8", "en"},
		{"en-GB", "en"},
		{"en-XA", "en-XA"},
		{"en_XA.UTF-8", "en-XA"},
		{"en-Latn-XA", "en"},
		// All twelve languages and regional/POSIX variants.
		{"fr", "fr-CA"},
		{"fr-FR", "fr-CA"},
		{"fr_FR.UTF-8", "fr-CA"},
		{"fr-CA", "fr-CA"},
		{"fr_CA.UTF-8", "fr-CA"},
		{"es", "es"},
		{"es-MX", "es"},
		{"es-ES", "es"},
		{"pt", "pt-BR"},
		{"pt-PT", "pt-BR"},
		{"pt-BR", "pt-BR"},
		{"de", "de"},
		{"de-AT", "de"},
		{"it", "it"},
		{"it-CH", "it"},
		{"tr", "tr"},
		{"tr-TR", "tr"},
		{"id", "id"},
		{"id-ID", "id"},
		{"in", "id"},
		{"in-ID", "id"},
		{"in_ID.UTF-8", "id"},
		{"ru", "ru"},
		{"ru-RU", "ru"},
		{"zh", "zh-Hans"},
		{"zh_CN", "zh-Hans"},
		{"zh-CN", "zh-Hans"},
		{"zh_CN.UTF-8", "zh-Hans"},
		{"zh_SG", "zh-Hans"},
		{"zh-SG", "zh-Hans"},
		{"zh-Hans", "zh-Hans"},
		{"zh-Hans-CN", "zh-Hans"},
		{"zh_TW", "zh-Hant"},
		{"zh-TW", "zh-Hant"},
		{"zh_TW.UTF-8", "zh-Hant"},
		{"zh_HK", "zh-Hant"},
		{"zh-HK", "zh-Hant"},
		{"zh_MO", "zh-Hant"},
		{"zh-MO", "zh-Hant"},
		{"zh-Hant", "zh-Hant"},
		{"zh-Hant-TW", "zh-Hant"},
		{"zh-Latn", "en"},
		{"ja", "ja"},
		{"ja-JP", "ja"},
		{"ko", "ko"},
		{"ko-KR", "ko"},
		// Languages that x/text matches to es, ru, tr, or id must stay English.
		{"eu", "en"},
		{"eu-ES", "en"},
		{"gl", "en"},
		{"gl-ES", "en"},
		{"be", "en"},
		{"be-BY", "en"},
		{"kk", "en"},
		{"kk-KZ", "en"},
		{"az", "en"},
		{"az-AZ", "en"},
		{"ms", "en"},
		{"ms-MY", "en"},
		// POSIX defaults and invalid values.
		{"C", "en"},
		{"C.UTF-8", "en"},
		{"POSIX", "en"},
		{"und", "en"},
		{"xx", "en"},
		{"", "en"},
	}
	for _, tc := range cases {
		if got := c.Match(tc.setting).String(); got != tc.want {
			t.Errorf("Match(%q) = %s, want %s", tc.setting, got, tc.want)
		}
	}
}

func TestMatchProviderFallsBackIndependently(t *testing.T) {
	core := allTwelveCatalogs(t)
	provider, err := Load(fstest.MapFS{
		"en.toml":      {Data: []byte("[\"ext.hi\"]\ndescription = \"d\"\nother = \"Hello\"\n")},
		"fr-CA.toml":   {Data: []byte("[\"ext.hi\"]\nother = \"Bonjour\"\n")},
		"zh-Hans.toml": {Data: []byte("[\"ext.hi\"]\nother = \"你好\"\n")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := core.Match("de").String(); got != "de" {
		t.Fatalf("core.Match(de) = %s, want de", got)
	}
	if got := provider.Match("de").String(); got != "en" {
		t.Errorf("provider.Match(de) = %s, want en", got)
	}
	if got := provider.Printer("de").T("ext.hi"); got != "Hello" {
		t.Errorf("provider.Printer(de) = %q, want Hello", got)
	}
	// Traditional Chinese must not fall back to Simplified Chinese.
	if got := core.Match("zh-TW").String(); got != "zh-Hant" {
		t.Fatalf("core.Match(zh-TW) = %s, want zh-Hant", got)
	}
	if got := provider.Match("zh-TW").String(); got != "en" {
		t.Errorf("provider.Match(zh-TW) = %s, want en", got)
	}
	if got := provider.Match("fr-FR").String(); got != "fr-CA" {
		t.Errorf("provider.Match(fr-FR) = %s, want fr-CA", got)
	}
}
