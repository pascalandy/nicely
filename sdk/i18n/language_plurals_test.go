package i18n

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
)

const realPluralMessageID = "qpdf.text.attachments"

type pluralLangSpec struct {
	// frenchRule expects 0, 1, and 1.5 to share one form and 2 to differ.
	frenchRule bool
	// russianRule expects 1, 2, and 5 to produce three pairwise distinct forms.
	russianRule bool
	// exactOneRule expects 1 to differ from 0 and 2, while 0 matches 2.
	exactOneRule bool
	// exactSize15MB pins exact Printer.Size(1_500_000) output when non-empty.
	exactSize15MB string
	// size15MBPrefix checks the formatted decimal prefix of Size(1_500_000).
	size15MBPrefix string
	// exactNumber1234 pins Printer.Number(1234.5, 1) when non-empty.
	exactNumber1234 string
}

// languagePluralSpecs holds AC-08 expectations per released language.
// PRs 5 and 6 activate rows automatically as their catalog files land.
var languagePluralSpecs = map[string]pluralLangSpec{
	"fr-CA":   {frenchRule: true, exactSize15MB: "1,5\u00a0Mo", exactNumber1234: "1\u00a0234,5"},
	"es":      {exactOneRule: true, size15MBPrefix: "1,5"},
	"pt-BR":   {frenchRule: true, size15MBPrefix: "1,5"},
	"de":      {exactOneRule: true, size15MBPrefix: "1,5"},
	"it":      {exactOneRule: true, size15MBPrefix: "1,5"},
	"tr":      {size15MBPrefix: "1,5"},
	"id":      {size15MBPrefix: "1,5"},
	"ru":      {russianRule: true, size15MBPrefix: "1,5\u00a0"},
	"zh-Hans": {size15MBPrefix: "1.5"},
	"zh-Hant": {size15MBPrefix: "1.5"},
	"ja":      {size15MBPrefix: "1.5"},
	"ko":      {size15MBPrefix: "1.5"},
}

// TestLanguagePluralsAndSizes proves AC-08 across active released languages.
// It checks French 0/1/1.5/2 and 1,5 Mo, plus Russian three-way plurals.
func TestLanguagePluralsAndSizes(t *testing.T) {
	root := filepath.Join("..", "..")
	qpdfDir := filepath.Join(root, "providers", "qpdf", "locales")
	sdkDir := filepath.Join(root, "sdk", "i18n", "locales")

	cats, err := Load(os.DirFS(sdkDir), os.DirFS(qpdfDir))
	if err != nil {
		t.Fatal(err)
	}
	enP := cats.Printer("en")

	// Control check for English on the real message.
	enSpec := pluralLangSpec{exactOneRule: true, exactSize15MB: "1.5 MB", exactNumber1234: "1,234.5"}
	for _, problem := range checkPluralSpec("en", enP, enP, realPluralMessageID, enSpec) {
		t.Error(problem)
	}

	checked := 0
	for _, lang := range ReleasedTranslations() {
		if !catalogExists(qpdfDir, lang) || !catalogExists(sdkDir, lang) {
			continue
		}
		spec, ok := languagePluralSpecs[lang]
		if !ok {
			t.Errorf("%s: missing entry in languagePluralSpecs", lang)
			continue
		}
		checked++
		t.Run(lang, func(t *testing.T) {
			for _, problem := range checkPluralSpec(lang, cats.Printer(lang), enP, realPluralMessageID, spec) {
				t.Error(problem)
			}
		})
	}
	if checked == 0 {
		t.Error("no released translation was checked")
	}
}

func catalogExists(dir, lang string) bool {
	_, err := os.Stat(filepath.Join(dir, lang+".toml"))
	return err == nil
}

func renderPluralCount(p *Printer, id string, count any, formatted string) (string, string, string) {
	got := p.localize(&goi18n.LocalizeConfig{
		MessageID:    id,
		PluralCount:  count,
		TemplateData: map[string]any{"Count": formatted},
	})
	if !strings.Contains(got, formatted) {
		return got, "", fmt.Sprintf("%s(%v): rendered %q lacks formatted count %q", id, count, got, formatted)
	}
	return got, strings.Replace(got, formatted, "<N>", 1), ""
}

func checkPluralSpec(lang string, p, enP *Printer, id string, spec pluralLangSpec) []string {
	var problems []string
	render := func(count any, formatted string) (string, string) {
		got, skel, errMsg := renderPluralCount(p, id, count, formatted)
		if errMsg != "" {
			problems = append(problems, lang+": "+errMsg)
		}
		return got, skel
	}

	got0, s0 := render(0, p.Number(0, 0))
	got1, s1 := render(1, p.Number(1, 0))
	got15, s15 := render("1.5", p.Number(1.5, 1))
	got2, s2 := render(2, p.Number(2, 0))

	if lang != "en" {
		_, en2, _ := renderPluralCount(enP, id, 2, enP.Number(2, 0))
		if s2 == en2 {
			problems = append(problems, fmt.Sprintf("%s: plural skeleton %q matches English %q", lang, s2, en2))
		}
	}

	if spec.frenchRule {
		if s0 != s1 {
			problems = append(problems, fmt.Sprintf("%s: 0 (%q) and 1 (%q) must share singular form", lang, got0, got1))
		}
		if s15 != s1 {
			problems = append(problems, fmt.Sprintf("%s: 1.5 (%q) and 1 (%q) must share singular form", lang, got15, got1))
		}
		if s2 == s1 {
			problems = append(problems, fmt.Sprintf("%s: 2 (%q) must differ from 1 (%q)", lang, got2, got1))
		}
		if !strings.Contains(got15, "1,5") {
			problems = append(problems, fmt.Sprintf("%s: 1.5 output %q lacks comma decimal 1,5", lang, got15))
		}
	}

	if spec.exactOneRule {
		if s0 != s2 {
			problems = append(problems, fmt.Sprintf("%s: 0 (%q) and 2 (%q) must share plural form", lang, got0, got2))
		}
		if s1 == s2 {
			problems = append(problems, fmt.Sprintf("%s: 1 (%q) must differ from 2 (%q)", lang, got1, got2))
		}
	}

	if spec.russianRule {
		got5, s5 := render(5, p.Number(5, 0))
		if s1 == s2 || s2 == s5 || s1 == s5 {
			problems = append(problems, fmt.Sprintf("%s: 1 (%q), 2 (%q), 5 (%q) must yield three distinct forms", lang, got1, got2, got5))
		}
		_, s21 := render(21, p.Number(21, 0))
		_, s22 := render(22, p.Number(22, 0))
		_, s11 := render(11, p.Number(11, 0))
		if s21 != s1 {
			problems = append(problems, fmt.Sprintf("%s: 21 (%q) should match 1 (%q)", lang, s21, s1))
		}
		if s22 != s2 {
			problems = append(problems, fmt.Sprintf("%s: 22 (%q) should match 2 (%q)", lang, s22, s2))
		}
		if s0 != s5 || s11 != s5 {
			problems = append(problems, fmt.Sprintf("%s: 0 (%q) and 11 (%q) should match 5 (%q)", lang, s0, s11, s5))
		}
	}

	size := p.Size(1_500_000)
	if spec.exactSize15MB != "" && size != spec.exactSize15MB {
		problems = append(problems, fmt.Sprintf("%s: Size(1_500_000) = %q, want %q", lang, size, spec.exactSize15MB))
	}
	if spec.size15MBPrefix != "" && !strings.HasPrefix(size, spec.size15MBPrefix) {
		problems = append(problems, fmt.Sprintf("%s: Size(1_500_000) = %q, want prefix %q", lang, size, spec.size15MBPrefix))
	}
	if spec.exactNumber1234 != "" {
		if got := p.Number(1234.5, 1); got != spec.exactNumber1234 {
			problems = append(problems, fmt.Sprintf("%s: Number(1234.5, 1) = %q, want %q", lang, got, spec.exactNumber1234))
		}
	}
	return problems
}

// TestCheckPluralSpecCatchesDefects proves checkPluralSpec accepts valid French
// and Russian catalogs and rejects ASCII spacing or collapsed plural forms.
func TestCheckPluralSpecCatchesDefects(t *testing.T) {
	baseEN := `
["qpdf.text.attachments"]
description = "Attachment count."
one = "{{.Count}} embedded file"
other = "{{.Count}} embedded files"

["size.megabytes"]
description = "Size in MB."
one = "{{.N}} MB"
other = "{{.N}} MB"
`
	load := func(fsys fs.FS, lang string) (*Printer, *Printer) {
		c, err := Load(fsys)
		if err != nil {
			t.Fatal(err)
		}
		return c.Printer(lang), c.Printer("en")
	}

	t.Run("french valid", func(t *testing.T) {
		fsys := fstest.MapFS{
			"en.toml": {Data: []byte(baseEN)},
			"fr-CA.toml": {Data: []byte(`
["qpdf.text.attachments"]
one = "{{.Count}} fichier intégré"
other = "{{.Count}} fichiers intégrés"

["size.megabytes"]
one = "{{.N}}` + "\u00a0" + `Mo"
other = "{{.N}}` + "\u00a0" + `Mo"
`)},
		}
		p, enP := load(fsys, "fr-CA")
		if problems := checkPluralSpec("fr-CA", p, enP, realPluralMessageID, languagePluralSpecs["fr-CA"]); len(problems) != 0 {
			t.Fatalf("unexpected problems: %v", problems)
		}
	})

	t.Run("french ASCII space rejected", func(t *testing.T) {
		fsys := fstest.MapFS{
			"en.toml": {Data: []byte(baseEN)},
			"fr-CA.toml": {Data: []byte(`
["qpdf.text.attachments"]
one = "{{.Count}} fichier intégré"
other = "{{.Count}} fichiers intégrés"

["size.megabytes"]
one = "{{.N}} Mo"
other = "{{.N}} Mo"
`)},
		}
		p, enP := load(fsys, "fr-CA")
		problems := checkPluralSpec("fr-CA", p, enP, realPluralMessageID, languagePluralSpecs["fr-CA"])
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), "Size(1_500_000)") {
			t.Fatalf("expected Size(1_500_000) failure, got %v", problems)
		}
	})

	t.Run("russian valid", func(t *testing.T) {
		fsys := fstest.MapFS{
			"en.toml": {Data: []byte(baseEN)},
			"ru.toml": {Data: []byte(`
["qpdf.text.attachments"]
one = "{{.Count}} вложенный файл"
few = "{{.Count}} вложенных файла"
many = "{{.Count}} вложенных файлов"
other = "{{.Count}} вложенного файла"

["size.megabytes"]
one = "{{.N}}` + "\u00a0" + `МБ"
few = "{{.N}}` + "\u00a0" + `МБ"
many = "{{.N}}` + "\u00a0" + `МБ"
other = "{{.N}}` + "\u00a0" + `МБ"
`)},
		}
		p, enP := load(fsys, "ru")
		if problems := checkPluralSpec("ru", p, enP, realPluralMessageID, languagePluralSpecs["ru"]); len(problems) != 0 {
			t.Fatalf("unexpected problems: %v", problems)
		}
	})

	t.Run("russian collapsed forms rejected", func(t *testing.T) {
		fsys := fstest.MapFS{
			"en.toml": {Data: []byte(baseEN)},
			"ru.toml": {Data: []byte(`
["qpdf.text.attachments"]
one = "{{.Count}} файл"
few = "{{.Count}} файлов"
many = "{{.Count}} файлов"
other = "{{.Count}} файлов"

["size.megabytes"]
one = "{{.N}}` + "\u00a0" + `МБ"
few = "{{.N}}` + "\u00a0" + `МБ"
many = "{{.N}}` + "\u00a0" + `МБ"
other = "{{.N}}` + "\u00a0" + `МБ"
`)},
		}
		p, enP := load(fsys, "ru")
		problems := checkPluralSpec("ru", p, enP, realPluralMessageID, languagePluralSpecs["ru"])
		if len(problems) == 0 || !strings.Contains(strings.Join(problems, "\n"), "three distinct forms") {
			t.Fatalf("expected three-distinct-forms failure, got %v", problems)
		}
	})
}
