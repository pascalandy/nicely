package i18n

import (
	"cmp"
	_ "embed"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
)

//go:embed glossary.toml
var glossaryTOML []byte

var (
	glossaryOnce  sync.Once
	glossaryTerms []string
)

// GlossaryTerms returns the shared terms from glossary.toml that stay
// unchanged across languages, ordered longest first.
func GlossaryTerms() []string {
	glossaryOnce.Do(func() {
		var file struct {
			Terms []string `toml:"terms"`
		}
		if err := toml.Unmarshal(glossaryTOML, &file); err != nil {
			panic(fmt.Errorf("i18n: invalid embedded glossary.toml: %w", err))
		}
		terms := slices.Clone(file.Terms)
		slices.SortFunc(terms, func(a, b string) int {
			if d := cmp.Compare(len(b), len(a)); d != 0 {
				return d
			}
			return strings.Compare(a, b)
		})
		glossaryTerms = terms
	})
	return slices.Clone(glossaryTerms)
}

// SameAsEnglishPrefix is the exact prefix of the only description a
// translation entry may carry.
const SameAsEnglishPrefix = "Same as English: "

// ParseSameAsEnglish parses a translation entry's exemption description. It
// returns the trimmed reason and true when desc has the exact prefix followed
// by non-empty text.
func ParseSameAsEnglish(desc string) (string, bool) {
	rest, ok := strings.CutPrefix(desc, SameAsEnglishPrefix)
	if !ok {
		return "", false
	}
	reason := strings.TrimSpace(rest)
	return reason, reason != ""
}

var (
	codeSpanPattern    = regexp.MustCompile("`[^`]+`")
	flagPattern        = regexp.MustCompile(`(^|[^A-Za-z0-9_])(--[A-Za-z0-9][A-Za-z0-9_-]*)`)
	placeholderPattern = regexp.MustCompile(`<[^<>\s]+>`)
)

// hasTranslatableText reports whether any letter remains in text after
// removing template actions, code spans, --flags, <placeholders>, glossary
// terms, numbers, and punctuation. It also returns any glossary terms matched.
func hasTranslatableText(text, leftDelim, rightDelim string) (bool, []string) {
	s := stripTemplateActions(text, leftDelim, rightDelim)
	s = codeSpanPattern.ReplaceAllString(s, " ")
	s = flagPattern.ReplaceAllString(s, "$1 ")
	s = placeholderPattern.ReplaceAllString(s, " ")

	masked := make([]bool, len(s))
	var matched []string
	for _, term := range GlossaryTerms() {
		if term == "" {
			continue
		}
		used := false
		for pos := 0; pos < len(s); {
			idx := strings.Index(s[pos:], term)
			if idx < 0 {
				break
			}
			start := pos + idx
			end := start + len(term)
			if !anyMasked(masked[start:end]) && isGlossaryBoundary(s, start, end) {
				for i := start; i < end; i++ {
					masked[i] = true
				}
				used = true
				pos = end
			} else {
				pos = start + 1
			}
		}
		if used {
			matched = append(matched, term)
		}
	}
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !masked[i] && unicode.IsLetter(r) {
			return true, matched
		}
		i += size
	}
	return false, matched
}

func stripTemplateActions(text, leftDelim, rightDelim string) string {
	if leftDelim == "" {
		leftDelim = "{{"
	}
	if rightDelim == "" {
		rightDelim = "}}"
	}
	var b strings.Builder
	for rest := text; rest != ""; {
		before, after, found := strings.Cut(rest, leftDelim)
		b.WriteString(before)
		if !found {
			break
		}
		b.WriteByte(' ')
		_, rest, found = strings.Cut(after, rightDelim)
		if !found {
			break
		}
	}
	return b.String()
}

func anyMasked(m []bool) bool {
	return slices.Contains(m, true)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// isGlossaryBoundary reports whether s[start:end] stands on token boundaries.
// It rejects word characters on either side and possessive apostrophes before
// a suffix, such as 's in JSON's.
func isGlossaryBoundary(s string, start, end int) bool {
	if start > 0 {
		prev, size := utf8.DecodeLastRuneInString(s[:start])
		if isWordRune(prev) {
			return false
		}
		if (prev == '\'' || prev == '\u2019') && start-size > 0 {
			before, _ := utf8.DecodeLastRuneInString(s[:start-size])
			if isWordRune(before) {
				return false
			}
		}
	}
	if end < len(s) {
		next, _ := utf8.DecodeRuneInString(s[end:])
		if isWordRune(next) {
			return false
		}
	}
	return true
}

// EnglishException describes a translation entry exempted from the English
// rule, either by an explicit description or because only glossary or
// non-translatable tokens remain.
type EnglishException struct {
	File   string
	ID     string
	Reason string
}

// FindEnglishExceptions scans all non-English catalogs in fsys and returns
// every entry exempted from the English rule, with its reason.
func FindEnglishExceptions(fsys fs.FS) ([]EnglishException, error) {
	enRaw, err := readCatalog(fsys, "en.toml")
	if err != nil {
		return nil, err
	}
	enForms := map[string]Forms{}
	for id, entry := range enRaw {
		m, err := goi18n.NewMessage(entry)
		if err != nil {
			continue
		}
		enForms[id] = formsFromMessage(m)
	}
	files, err := fs.Glob(fsys, "*.toml")
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var out []EnglishException
	for _, file := range files {
		if file == "en.toml" {
			continue
		}
		catalog, err := readCatalog(fsys, file)
		if err != nil {
			return nil, err
		}
		for _, id := range slices.Sorted(maps.Keys(catalog)) {
			enEntry, ok := enForms[id]
			if !ok {
				continue
			}
			entry := catalog[id]
			if rawDesc, hasDesc := entry["description"]; hasDesc {
				if desc, ok := rawDesc.(string); ok {
					if reason, valid := ParseSameAsEnglish(desc); valid {
						out = append(out, EnglishException{File: file, ID: id, Reason: SameAsEnglishPrefix + reason})
						continue
					}
				}
			}
			m, err := goi18n.NewMessage(entry)
			if err != nil {
				continue
			}
			trForms := formsFromMessage(m)
			var terms []string
			matchedEqual := false
			for _, name := range allPluralForms {
				val := trForms.get(name)
				if val == "" {
					continue
				}
				ref := enEntry.get(name)
				if ref == "" {
					ref = enEntry.Other
				}
				if val != ref {
					continue
				}
				translatable, found := hasTranslatableText(val, m.LeftDelim, m.RightDelim)
				if !translatable {
					matchedEqual = true
					for _, term := range found {
						if !slices.Contains(terms, term) {
							terms = append(terms, term)
						}
					}
				}
			}
			if matchedEqual {
				reason := "non-translatable"
				if len(terms) > 0 {
					reason = "glossary (" + strings.Join(terms, ", ") + ")"
				}
				out = append(out, EnglishException{File: file, ID: id, Reason: reason})
			}
		}
	}
	return out, nil
}
