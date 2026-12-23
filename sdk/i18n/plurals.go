package i18n

import (
	"crypto/sha256"
	"fmt"
	"slices"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
)

// releasedTranslations is the single source of truth for the non-English
// translations required for a release. Together with en, they cover the
// twelve languages, with Chinese in Simplified and Traditional scripts.
var releasedTranslations = []string{
	"fr-CA",
	"es",
	"pt-BR",
	"de",
	"it",
	"tr",
	"id",
	"ru",
	"zh-Hans",
	"zh-Hant",
	"ja",
	"ko",
}

// ReleasedTranslations returns a copy of the canonical BCP 47 tags of every
// non-English translation required for a release.
func ReleasedTranslations() []string { return slices.Clone(releasedTranslations) }

// Forms holds the CLDR plural forms of one catalog entry.
type Forms struct {
	Zero  string
	One   string
	Two   string
	Few   string
	Many  string
	Other string
}

// allPluralForms lists the six CLDR plural form names in canonical order.
var allPluralForms = []string{"zero", "one", "two", "few", "many", "other"}

func formsFromMessage(m *goi18n.Message) Forms {
	return Forms{
		Zero:  m.Zero,
		One:   m.One,
		Two:   m.Two,
		Few:   m.Few,
		Many:  m.Many,
		Other: m.Other,
	}
}

func (f Forms) get(name string) string {
	switch name {
	case "zero":
		return f.Zero
	case "one":
		return f.One
	case "two":
		return f.Two
	case "few":
		return f.Few
	case "many":
		return f.Many
	case "other":
		return f.Other
	default:
		return ""
	}
}

// Hash computes the stable digest of an English catalog entry's plural forms.
// It covers every non-empty plural form and ignores description and hash.
func Hash(f Forms) string {
	h := sha256.New()
	for _, name := range allPluralForms {
		v := f.get(name)
		if v == "" {
			continue
		}
		_, _ = fmt.Fprintf(h, "%s:%d:%s\n", name, len(v), v)
	}
	return fmt.Sprintf("sha256-%x", h.Sum(nil))
}

// PluralSpec describes the CLDR cardinal plural forms of one language tag.
// Optional holds forms that go-i18n supports but falls back to other when
// omitted, such as Romance many for exact millions. OneIsExactOne reports
// whether the one form selects only the numeric value 1.
type PluralSpec struct {
	Required      []string
	Optional      []string
	OneIsExactOne bool
}

// romanceManyBases are the Romance language bases whose CLDR cardinal rules
// add a many form for exact millions, which go-i18n falls back to other.
var romanceManyBases = []string{"ca", "es", "fr", "it", "lld", "pt", "scn", "vec"}

// PluralForms returns the CLDR cardinal plural forms of tag. Unknown or
// unsupported languages return other only and never panic.
func PluralForms(tag language.Tag) PluralSpec {
	seen := map[plural.Form]bool{plural.Other: true}
	oneExact := plural.Cardinal.MatchPlural(tag, 1, 0, 0, 0, 0) == plural.One
	for i := 0; i <= 105; i++ {
		f := plural.Cardinal.MatchPlural(tag, i, 0, 0, 0, 0)
		seen[f] = true
		if i != 1 && f == plural.One {
			oneExact = false
		}
	}
	decimals := [][5]int{
		{0, 1, 1, 1, 1},
		{0, 1, 1, 5, 5},
		{1, 1, 1, 0, 0},
		{1, 1, 1, 5, 5},
		{2, 1, 1, 5, 5},
		{0, 2, 2, 11, 11},
		{1000000, 0, 0, 0, 0},
	}
	for _, d := range decimals {
		f := plural.Cardinal.MatchPlural(tag, d[0], d[1], d[2], d[3], d[4])
		seen[f] = true
		if (d[0] != 1 || d[3] != 0) && f == plural.One {
			oneExact = false
		}
	}
	order := []struct {
		form plural.Form
		name string
	}{
		{plural.Zero, "zero"},
		{plural.One, "one"},
		{plural.Two, "two"},
		{plural.Few, "few"},
		{plural.Many, "many"},
		{plural.Other, "other"},
	}
	var spec PluralSpec
	for _, item := range order {
		if seen[item.form] {
			spec.Required = append(spec.Required, item.name)
		}
	}
	base, _ := tag.Base()
	if slices.Contains(romanceManyBases, base.String()) && !slices.Contains(spec.Required, "many") {
		spec.Optional = []string{"many"}
	}
	spec.OneIsExactOne = seen[plural.One] && oneExact
	return spec
}
