package providertest

import (
	"io/fs"
	"strings"
	"testing"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/pascalandy/nicely/sdk/i18n"
)

// A ConfirmCase is one answer to a confirmation in one shipped language.
type ConfirmCase struct {
	Name     string        // the language and the answer
	Printer  *i18n.Printer // speaks that language
	Input    string        // what the human types, with its line end
	Choices  string        // what the question shows, such as [o/N]
	Accepted bool
}

// ConfirmCases returns the answers to test on a confirmation, in English and in
// each translation that the SDK ships. In each language, the cases are:
//   - every local yes, in lowercase and in capitals
//   - y and yes
//   - another word and an empty line, which refuse
//
// The caller passes the folder of its own catalogs, so its messages speak the
// same language.
func ConfirmCases(t testing.TB, locales fs.FS) []ConfirmCase {
	t.Helper()
	cats, err := i18n.Load(i18n.Locales(), locales)
	if err != nil {
		t.Fatal(err)
	}
	langs := []string{"en"}
	for _, lang := range i18n.ReleasedTranslations() {
		if _, err := fs.Stat(i18n.Locales(), lang+".toml"); err == nil {
			langs = append(langs, lang)
		}
	}
	if len(langs) == 1 {
		t.Fatal("the SDK ships no translation, so no local answer is tested")
	}
	var all []ConfirmCase
	for _, lang := range langs {
		p := cats.Printer(lang)
		add := func(answer string, accepted bool) {
			all = append(all, ConfirmCase{Name: lang + " " + answer, Printer: p, Input: answer + "\n", Choices: p.T("confirm.choices"), Accepted: accepted})
		}
		local := 0
		for answer := range strings.SplitSeq(p.T("confirm.yes"), ",") {
			answer = strings.TrimSpace(answer)
			if answer != "y" && answer != "yes" {
				local++
			}
			add(answer, true)
			add(cases.Upper(language.Make(lang)).String(answer), true)
		}
		if lang != "en" && local == 0 {
			t.Fatalf("%s: confirm.yes holds no local answer", lang)
		}
		add("y", true)
		add("yes", true)
		add("nope", false)
		add("", false)
	}
	return all
}
