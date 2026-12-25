package client

import (
	"regexp"
	"slices"
	"strings"
)

// A dictionary can count the period as a part of a word, as the French and the German ones do. hunspell then names the last
// word of a sentence with its period, and suggests words without it. So the client completes each suggestion.

// complete gives a suggestion the periods at both ends of the misspelled word, so it can replace that whole word.
// A suggestion such as the abbreviation etc. has a period of its own, which counts.
func complete(word, suggestion string) string {
	bare := strings.Trim(word, ".")
	if bare == "" {
		return suggestion
	}
	if before, _, _ := strings.Cut(word, bare); !strings.HasPrefix(suggestion, ".") {
		suggestion = before + suggestion
	}
	own := len(suggestion) - len(strings.TrimRight(suggestion, "."))
	return suggestion + strings.Repeat(".", max(0, len(word)-len(strings.TrimRight(word, "."))-own))
}

// completeAll completes each suggestion, and drops one that then stands there twice, such as Bsp and Bsp. in German.
func completeAll(word string, suggestions []string) []string {
	all := []string{}
	for _, s := range suggestions {
		if s = complete(word, s); !slices.Contains(all, s) {
			all = append(all, s)
		}
	}
	return all
}

// afterPeriods reports a word with a period before it, such as ...hello. hunspell calls it wrong even when the word is right,
// so no correction touches it.
func afterPeriods(word string) bool { return strings.HasPrefix(word, ".") }

var (
	sedParts = regexp.MustCompile(`^([0-9]+s/)((?:\\.|[^/\\])*)/((?:\\.|[^/\\])*)(/g; # .*)$`)
	escaped  = regexp.MustCompile(`\\(.)`)
)

// completeSed does the same for one line of a sed script, and drops the line of a word after periods.
func completeSed(line string) (string, bool) {
	parts := sedParts.FindStringSubmatch(line)
	if parts == nil {
		return line, true
	}
	word, suggestion := escaped.ReplaceAllString(parts[2], "$1"), escaped.ReplaceAllString(parts[3], "$1")
	if afterPeriods(word) {
		return "", false
	}
	added := strings.TrimPrefix(complete(word, suggestion), suggestion)
	return parts[1] + parts[2] + "/" + parts[3] + added + parts[4], true
}
