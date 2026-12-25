package client

import (
	"regexp"
	"strings"
)

// A dictionary can count the period as a part of a word, as the French and the German ones do. hunspell then names the last
// word of a sentence with its period, and offers suggestions without it. So a plain replacement would remove the period.

// periods gives the periods at the end of a word.
func periods(word string) string { return word[len(strings.TrimRight(word, ".")):] }

// keepPeriods puts the periods of a misspelled word after its replacement, unless the replacement has its own.
func keepPeriods(from, to string) string {
	if strings.HasSuffix(to, ".") {
		return to
	}
	return to + periods(from)
}

// barePair takes the same periods from the end of a word and of its suggestions.
func barePair(word string, suggestions []string) (string, []string) {
	end := periods(word)
	if end == "" || end == word {
		return word, suggestions
	}
	bare := make([]string, len(suggestions))
	for i, s := range suggestions {
		bare[i] = strings.TrimSuffix(s, end)
	}
	return strings.TrimSuffix(word, end), bare
}

var sedPeriods = regexp.MustCompile(`^([0-9]+s/[^/]*?)((?:\\\.)+)/([^/]*)(/g; # .*)$`)

// keepSedPeriods does the same for one line of a sed script, where a backslash stands before each period.
func keepSedPeriods(line string) string {
	parts := sedPeriods.FindStringSubmatch(line)
	if parts == nil {
		return line
	}
	return parts[1] + parts[2] + "/" + keepPeriods(strings.ReplaceAll(parts[2], `\`, ""), parts[3]) + parts[4]
}
