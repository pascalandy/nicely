package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/markdown"
)

const translationsDir = "docs/translations"

// translatedPages are the English pages that each language translates.
var translatedPages = []string{"README.md", "docs/explanation/how-nicely-works.md", "docs/how-to/installation.md", "docs/how-to/keys.md"}

// translationMark is the first line of a translation. It names the English
// page and the digest of the text that the translation follows. The digest
// comes first, because a leak rule reads "keys.md" before it as a key.
var translationMark = regexp.MustCompile(`^<!-- sha256:([0-9a-f]{64}) of (\S+) -->$`)

// translationSource finds the English page in the first line of a translation
// without a digest yet, or with a broken one.
var translationSource = regexp.MustCompile(`^<!-- (?:.* )?of (\S+) -->$`)

const renamedReadme = ": name it README.md, which GitHub shows with the folder"

// translation is one translated page, with the English page that it follows.
type translation struct {
	path, source, text, english string
	stamped, stale              bool
}

// languageLine is the line of links to the other languages in an English page.
var languageLine = regexp.MustCompile(`(?m)^\*\*English\*\* · .*\n`)

// digest covers an English page without its language line, so that a new
// language makes no existing translation stale.
func digest(english string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(languageLine.ReplaceAllString(english, ""))))
}

// translationLanguages returns the language folders, in order.
func translationLanguages(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, translationsDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var languages []string
	for _, e := range entries {
		if e.IsDir() {
			languages = append(languages, e.Name())
		}
	}
	return languages, err
}

// strayTranslations reports each file beside the language folders.
func strayTranslations(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, translationsDir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var problems []string
	for _, e := range entries {
		if !e.IsDir() {
			problems = append(problems, path.Join(translationsDir, e.Name())+": "+translationsDir+" holds language folders only")
		}
	}
	return problems, nil
}

// readTranslations reads each translated page. Its first line names the English
// page, because the file name is in the language of the page. It reports a
// missing page, a second translation of a page, and a first line without a source.
func readTranslations(root string) ([]translation, []string, error) {
	languages, err := translationLanguages(root)
	if err != nil {
		return nil, nil, err
	}
	var pages []translation
	problems, err := strayTranslations(root)
	if err != nil {
		return nil, nil, err
	}
	english := map[string]string{}
	for _, source := range translatedPages {
		if len(languages) == 0 {
			break
		}
		data, err := os.ReadFile(filepath.Join(root, source))
		if err != nil {
			return nil, nil, err
		}
		english[source] = string(data)
	}
	for _, language := range languages {
		folder := path.Join(translationsDir, language)
		entries, err := os.ReadDir(filepath.Join(root, folder))
		if err != nil {
			return nil, nil, err
		}
		found := map[string]string{}
		for _, e := range entries {
			name := path.Join(folder, e.Name())
			if e.IsDir() {
				problems = append(problems, name+": a language folder holds pages only")
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				return nil, nil, err
			}
			first, _, _ := strings.Cut(string(data), "\n")
			source := ""
			if match := translationSource.FindStringSubmatch(first); match != nil {
				source = match[1]
			}
			if !slices.Contains(translatedPages, source) {
				problems = append(problems, fmt.Sprintf("%s:1: the first line must be <!-- sha256:<digest> of <page> -->, with one of %s", name, strings.Join(translatedPages, ", ")))
				continue
			}
			if other, ok := found[source]; ok {
				problems = append(problems, fmt.Sprintf("%s: translates %s, as %s does", name, source, other))
				continue
			}
			found[source] = name
			if source == "README.md" && e.Name() != source {
				problems = append(problems, name+renamedReadme)
			}
			page := translation{path: name, source: source, text: string(data), english: english[source]}
			mark := translationMark.FindStringSubmatch(first)
			if mark == nil {
				problems = append(problems, fmt.Sprintf("%s:1: the first line holds no digest; run just translations --stamp %s", name, name))
			}
			page.stamped = mark != nil
			page.stale = page.stamped && mark[1] != digest(page.english)
			pages = append(pages, page)
		}
		for _, source := range translatedPages {
			if found[source] == "" {
				problems = append(problems, fmt.Sprintf("%s: missing translation of %s", folder, source))
			}
		}
	}
	return pages, problems, nil
}

// checkTranslations refuses an incomplete language, and a page that does not
// link to its other languages. In a current translation, it also refuses code
// blocks or headings that differ from the English page. A stale page passes
// here, so that a change to an English page never waits for its translations.
func checkTranslations(root string) ([]string, error) {
	pages, problems, err := readTranslations(root)
	if err != nil {
		return nil, err
	}
	for _, source := range translatedPages {
		versions := []string{source}
		for _, page := range pages {
			if page.source == source {
				versions = append(versions, page.path)
			}
		}
		if len(versions) == 1 {
			continue
		}
		for _, from := range versions {
			data, err := os.ReadFile(filepath.Join(root, from))
			if err != nil {
				return nil, err
			}
			var targets []string
			for _, l := range links(string(data)) {
				targets = append(targets, path.Join(path.Dir(from), l.target))
			}
			for _, to := range versions {
				if to != from && !slices.Contains(targets, to) {
					problems = append(problems, fmt.Sprintf("%s: the language line must link to %s", from, to))
				}
			}
		}
	}
	for _, page := range pages {
		if !page.stamped || page.stale {
			continue
		}
		code, headings := outline(page.text)
		englishCode, englishHeadings := outline(page.english)
		if code != englishCode {
			problems = append(problems, fmt.Sprintf("%s: the code blocks differ from those of %s", page.path, page.source))
		}
		if !slices.Equal(headings, englishHeadings) {
			problems = append(problems, fmt.Sprintf("%s: the headings do not follow those of %s", page.path, page.source))
		}
	}
	return problems, nil
}

// outline returns the code blocks of a page, and the level of each heading.
func outline(text string) (string, []int) {
	var code strings.Builder
	var headings []int
	reader := markdown.NewReader(text)
	for line := range strings.SplitSeq(text, "\n") {
		l := reader.Next(line)
		if l.Kind != markdown.Prose {
			code.WriteString(line + "\n")
			continue
		}
		if l.Level != 0 {
			headings = append(headings, l.Level)
		}

	}
	return code.String(), headings
}

// runTranslations lists the stale translations and fails when one is stale.
// With --stamp, it records that the named pages follow the current English.
func runTranslations(args []string, out io.Writer) error {
	if len(args) == 0 || len(args) > 1 && (args[1] != "--stamp" || len(args) == 2) {
		return errors.New("usage: plan translations <repository root> [--stamp <page>...]")
	}
	root := args[0]
	if len(args) > 1 {
		return stampTranslations(root, args[2:])
	}
	pages, problems, err := readTranslations(root)
	if err != nil {
		return err
	}
	for _, page := range pages {
		if page.stale {
			problems = append(problems, fmt.Sprintf("%s: stale, because %s changed", page.path, page.source))
		}
	}
	if len(problems) > 0 {
		if _, err := io.WriteString(out, strings.Join(problems, "\n")+"\n"); err != nil {
			return err
		}
		return fmt.Errorf("%d translations to update; see docs/how-to/translations.md", len(problems))
	}
	if len(pages) == 0 {
		return fmt.Errorf("%s holds no translated page", translationsDir)
	}
	_, err = fmt.Fprintf(out, "%d translated pages follow the current English\n", len(pages))
	return err
}

// stampTranslations writes the digest of the English page that the first line
// of each page names.
func stampTranslations(root string, pages []string) error {
	for _, page := range pages {
		page = path.Clean(filepath.ToSlash(page))
		if path.Dir(path.Dir(page)) != translationsDir {
			return fmt.Errorf("%s is not in a language folder of %s", page, translationsDir)
		}
		data, err := os.ReadFile(filepath.Join(root, page))
		if err != nil {
			return err
		}
		first, rest, _ := strings.Cut(string(data), "\n")
		match := translationSource.FindStringSubmatch(first)
		if match == nil || !slices.Contains(translatedPages, match[1]) {
			return fmt.Errorf("%s: start it with <!-- of <page> -->, where the page is one of %s", page, strings.Join(translatedPages, ", "))
		}
		if match[1] == "README.md" && path.Base(page) != match[1] {
			return errors.New(page + renamedReadme)
		}
		english, err := os.ReadFile(filepath.Join(root, match[1]))
		if err != nil {
			return err
		}
		text := fmt.Sprintf("<!-- sha256:%s of %s -->\n%s", digest(string(english)), match[1], rest)
		if err := os.WriteFile(filepath.Join(root, page), []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}
