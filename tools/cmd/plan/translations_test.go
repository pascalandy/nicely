package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	frenchKeys  = "docs/translations/fr-CA/cles.md"
	spanishKeys = "docs/translations/es-419/claves.md"
)

// translatedName returns a file name in the language of the page.
func translatedName(language, source string) string {
	if source == "docs/how-to/keys.md" {
		return map[string]string{"fr-CA": frenchKeys, "es-419": spanishKeys}[language]
	}
	return "docs/translations/" + language + "/" + filepath.Base(source)
}

// translated writes the English pages and two languages that follow them.
func translated(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, source := range translatedPages {
		versions := []struct{ name, title, page string }{
			{"English", "Title", source},
			{"Français", "Titre", translatedName("fr-CA", source)},
			{"Español", "Título", translatedName("es-419", source)},
		}
		for _, v := range versions {
			var names []string
			for _, other := range versions {
				to, err := filepath.Rel(filepath.Dir(v.page), other.page)
				if err != nil {
					t.Fatal(err)
				}
				name := "[" + other.name + "](" + to + ")"
				if other == v {
					name = "**" + v.name + "**"
				}
				names = append(names, name)
			}
			mark := ""
			if v.page != source {
				mark = "<!-- of " + source + " -->\n"
			}
			write(t, filepath.Join(root, v.page), mark+"# "+v.title+"\n\n"+strings.Join(names, " · ")+"\n\n## "+v.title+"\n\n```bash\nncly doctor\n```\n")
		}
		stamp(t, root, versions[1].page, versions[2].page)
	}
	return root
}

func stamp(t *testing.T, root string, pages ...string) {
	t.Helper()
	if err := run(append([]string{"translations", root, "--stamp"}, pages...), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
}

func editPage(t *testing.T, root, page, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, page))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, page), edit(string(data), old, replacement))
}

func TestCheckTranslations(t *testing.T) {
	for _, c := range []struct {
		name  string
		plant func(t *testing.T, root string)
		want  string
	}{
		{"complete languages", func(*testing.T, string) {}, ""},
		{"missing page", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, frenchKeys)); err != nil {
				t.Fatal(err)
			}
		}, "docs/translations/fr-CA: missing translation of docs/how-to/keys.md"},
		{"page without a source", func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs/translations/fr-CA/providers.md"), "# Providers\n")
		}, "docs/translations/fr-CA/providers.md:1: the first line must be"},
		{"two translations of a page", func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs/translations/fr-CA/keys.md"), "<!-- of docs/how-to/keys.md -->\n# Titre\n")
		}, "docs/translations/fr-CA/keys.md: translates docs/how-to/keys.md, as " + frenchKeys + " does"},
		{"readme with another name", func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, "docs/translations/fr-CA/README.md"), filepath.Join(root, "docs/translations/fr-CA/lisez-moi.md")); err != nil {
				t.Fatal(err)
			}
		}, "docs/translations/fr-CA/lisez-moi.md: name it README.md"},
		{"first line without a digest", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "<!-- sha256", "<!-- md5")
		}, frenchKeys + ":1: the first line holds no digest"},
		{"first line with a short digest", func(t *testing.T, root string) {
			write(t, filepath.Join(root, frenchKeys), "<!-- sha256:deadbeef of docs/how-to/keys.md -->\n# Titre\n")
		}, frenchKeys + ":1: the first line holds no digest"},
		{"file beside the languages", func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs/translations/README.md"), "# Translations\n")
		}, "docs/translations/README.md: docs/translations holds language folders only"},
		{"folder in a language", func(t *testing.T, root string) {
			write(t, filepath.Join(root, "docs/translations/fr-CA/images/note.md"), "# Note\n")
		}, "docs/translations/fr-CA/images: a language folder holds pages only"},
		{"first line of a page in English only", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, " of docs/how-to/keys.md", " of docs/reference/providers.md")
		}, frenchKeys + ":1: the first line must be"},
		{"translation without a link to English", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "[English](../../how-to/keys.md)", "English")
		}, frenchKeys + ": the language line must link to docs/how-to/keys.md"},
		{"translation without a link to another one", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "[Español](../es-419/claves.md)", "Español")
		}, frenchKeys + ": the language line must link to " + spanishKeys},
		{"English without a link to a translation", func(t *testing.T, root string) {
			editPage(t, root, "docs/how-to/keys.md", "[Français](../translations/fr-CA/cles.md)", "Français")
		}, "docs/how-to/keys.md: the language line must link to " + frenchKeys},
		{"changed command", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "ncly doctor", "ncly docteur")
		}, frenchKeys + ": the code blocks differ"},
		{"missing heading", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "## Titre", "Titre")
		}, frenchKeys + ": the headings do not follow"},
		{"other heading level", func(t *testing.T, root string) {
			editPage(t, root, frenchKeys, "## Titre", "### Titre")
		}, frenchKeys + ": the headings do not follow"},
		{"stale page passes", func(t *testing.T, root string) {
			editPage(t, root, "docs/how-to/keys.md", "ncly doctor", "ncly doctor --json")
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := translated(t)
			c.plant(t, root)
			problems, err := checkTranslations(root)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(problems, "\n")
			if c.want == "" && got != "" || !strings.Contains(got, c.want) {
				t.Errorf("problems = %q, want %q", got, c.want)
			}
			var out strings.Builder
			_ = run([]string{"check", root}, &out)
			if !strings.Contains(out.String(), c.want) {
				t.Errorf("plan check printed %q, want %q", out.String(), c.want)
			}
		})
	}
}

func TestTranslationsListsStalePagesUntilTheStamp(t *testing.T) {
	root := translated(t)
	list := func() (string, error) {
		var out strings.Builder
		err := run([]string{"translations", root}, &out)
		return out.String(), err
	}
	editPage(t, root, "docs/how-to/keys.md", "## Title", "## Use a key")
	got, err := list()
	if err == nil || !strings.Contains(got, frenchKeys+": stale, because docs/how-to/keys.md changed\n") || strings.Count(got, "\n") != 2 {
		t.Fatalf("err = %v, output = %q", err, got)
	}
	editPage(t, root, frenchKeys, "<!-- sha256", "<!-- md5")
	stamp(t, root, frenchKeys, spanishKeys)
	if got, err := list(); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	data, err := os.ReadFile(filepath.Join(root, frenchKeys))
	if err != nil || strings.Count(string(data), "<!--") != 1 {
		t.Errorf("the stamp left another one (%v):\n%s", err, data)
	}
}

func TestStampRefusesAPageOutOfPlace(t *testing.T) {
	root := translated(t)
	write(t, filepath.Join(root, "docs/reference/providers.md"), "# Providers\n")
	for page, first := range map[string]string{
		"docs/how-to/keys.md":                  "# Title",
		"docs/notes.md":                        "<!-- of docs/how-to/keys.md -->",
		"docs/translations/fr-CA/providers.md": "<!-- of docs/reference/providers.md -->",
		"docs/translations/fr-CA/lisez-moi.md": "<!-- of README.md -->",
	} {
		write(t, filepath.Join(root, page), first+"\n")
		if err := run([]string{"translations", root, "--stamp", page}, &strings.Builder{}); err == nil {
			t.Errorf("stamp accepted %s", page)
		}
	}
}

func TestTranslationsListsANewPageOnce(t *testing.T) {
	root := translated(t)
	write(t, filepath.Join(root, frenchKeys), "<!-- of docs/how-to/keys.md -->\n# Titre\n")
	var out strings.Builder
	err := run([]string{"translations", root}, &out)
	if err == nil || strings.Count(out.String(), "\n") != 1 || !strings.Contains(out.String(), "holds no digest") {
		t.Errorf("err = %v, output = %q", err, out.String())
	}
}

func TestANewLanguageLeavesTheOthersCurrent(t *testing.T) {
	root := translated(t)
	editPage(t, root, "docs/how-to/keys.md", "**English**", "**English** · [Deutsch](../translations/de/keys.md)")
	if err := run([]string{"translations", root}, &strings.Builder{}); err != nil {
		t.Error(err)
	}
}

func TestTranslationsRefusesARootWithoutPages(t *testing.T) {
	if err := run([]string{"translations", t.TempDir()}, &strings.Builder{}); err == nil {
		t.Error("the release gate passed without a translated page")
	}
}
