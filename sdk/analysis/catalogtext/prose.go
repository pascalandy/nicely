package catalogtext

import (
	"regexp"
	"strings"
	"unicode"
)

// fmtVerb matches a Go fmt formatting verb such as %s, %q, %-*s, %.1f, or %%.
var fmtVerb = regexp.MustCompile(`%(?:%|[-+# 0]*(?:\*|\d+)?(?:\.(?:\*|\d+))?[vTtbcdoOqxXUeEfFgGspw])`)

// hasLetters reports whether s holds at least one Unicode letter.
func hasLetters(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// isCommandHint reports whether s is a CLI command or flag fragment allowed in a hint.
func isCommandHint(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || !hasLetters(trimmed) {
		return true
	}
	if trimmed == "ncly" || strings.HasPrefix(trimmed, "ncly ") || strings.HasPrefix(trimmed, "ncly-") {
		return true
	}
	return isFlagFragment(trimmed)
}

// isFlagFragment reports whether every whitespace token in s is a CLI flag,
// placeholder, or short non-prose flag argument such as "--timeout 30s".
func isFlagFragment(s string) bool {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return true
	}
	if !strings.HasPrefix(fields[0], "-") {
		return false
	}
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-") || strings.HasPrefix(f, "<") || strings.HasPrefix(f, "[") {
			continue
		}
		if hasDigit(f) || !isWord(f) {
			continue
		}
		return false
	}
	return true
}

// isProse reports whether s looks like English prose rather than an identifier,
// format specifier, file path, flag fragment, or CLI command.
func isProse(s string) bool {
	return isProseString(s, false)
}

// isFmtProse reports whether a fmt format string carries English prose outside
// its format verbs.
func isFmtProse(s string) bool {
	return isProseString(s, true)
}

func isProseString(s string, stripFmt bool) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return false
	}
	// HTML markers such as "<!-- skill-dir: %s -->\n" are machine headers.
	if strings.HasPrefix(trimmed, "<!--") && strings.HasSuffix(trimmed, "-->") {
		return false
	}
	if stripFmt {
		trimmed = strings.TrimSpace(fmtVerb.ReplaceAllString(trimmed, " "))
	}
	if !hasLetters(trimmed) {
		return false
	}
	if trimmed == "ncly" || strings.HasPrefix(trimmed, "ncly ") || strings.HasPrefix(trimmed, "ncly-") {
		return false
	}
	if isFlagFragment(trimmed) {
		return false
	}
	words := proseWords(trimmed)
	if len(words) >= 2 {
		return true
	}
	if len(words) == 1 && isSentenceWord(trimmed, words[0]) {
		return true
	}
	return false
}

// combinedProse checks whether literal fragments joined by "+" form English prose.
func combinedProse(parts []string) bool {
	var all []string
	for _, part := range parts {
		if isProse(part) {
			return true
		}
		all = append(all, proseWords(part)...)
	}
	return len(all) >= 2
}

// proseWords splits s into whitespace tokens and returns words that look like
// natural-language words rather than flags, paths, variables, or numbers.
func proseWords(s string) []string {
	var words []string
	for _, tok := range strings.Fields(s) {
		if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "$") || strings.HasPrefix(tok, "%") {
			continue
		}
		if strings.Contains(tok, "://") || strings.Contains(tok, "/") {
			continue
		}
		clean := strings.Trim(tok, ".,:;!?()[]{}\"'`<>")
		if isWord(clean) {
			words = append(words, clean)
		}
	}
	return words
}

// isWord reports whether tok looks like a natural-language word: at least two
// letters, no path or identifier punctuation, and not an uppercase code.
func isWord(tok string) bool {
	if tok == "" {
		return false
	}
	if strings.ContainsAny(tok, "_/.") {
		return false
	}
	letters := 0
	allUpper := true
	for _, r := range tok {
		if unicode.IsLetter(r) {
			letters++
			if !unicode.IsUpper(r) {
				allUpper = false
			}
			continue
		}
		if r == '\'' || r == '-' {
			continue
		}
		if unicode.IsDigit(r) {
			return false
		}
		return false
	}
	if letters < 2 {
		return false
	}
	// Preserve short all-caps tokens like "OK" or "ID" unless part of a sentence.
	return !allUpper || letters >= 4
}

// isSentenceWord reports whether a single-word string looks like a sentence
// ending in punctuation or a label ending in a colon, such as "Failed." or "failed:".
func isSentenceWord(trimmed, word string) bool {
	last := trimmed[len(trimmed)-1]
	if last == ':' {
		return true
	}
	r := []rune(word)[0]
	if !unicode.IsUpper(r) {
		return false
	}
	return last == '.' || last == '!' || last == '?'
}

func hasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}
