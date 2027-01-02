package client

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// textFormats are the dates that add-text finds without an input format.
var textFormats = []string{
	"%Y-%m-%dT%H:%M:%S%Z", "%Y-%m-%d %H:%M:%S%Z", "%Y-%m-%dT%H:%M:%S", "%Y-%m-%d %H:%M:%S",
	"%Y-%m-%dT%H:%M%Z", "%Y-%m-%d %H:%M%Z", "%Y-%m-%dT%H:%M", "%Y-%m-%d %H:%M", "%Y-%m-%d",
}

// specPatterns are the forms of the input specifiers, except the names.
// dateadd has the last word on each value, so they only find candidates.
var specPatterns = map[string]string{
	"%%": "%", "%Y": `[0-9]{4}`, "%y": `[0-9]{2}`, "%m": `(?:1[0-2]|0?[1-9])`, "%d": `(?:3[01]|[12][0-9]|0?[1-9])`,
	"%H": `(?:2[0-3]|[01]?[0-9])`, "%I": `(?:1[0-2]|0?[1-9])`, "%M": `[0-5][0-9]`, "%p": `(?i:[ap]m)`, "%s": `-?[0-9]+`,
	"%F": `[0-9]{4}-(?:1[0-2]|0?[1-9])-(?:3[01]|[12][0-9]|0?[1-9])`,
	"%Z": `(?:Z|([+-](?:0[0-9]|1[0-4]))(?::?([0-5][0-9]))?)`,
}

// Borders of a value. A text that goes on over one of them is not that value.
var (
	clockBefore = regexp.MustCompile(`[0-9]:$`)
	clockStart  = regexp.MustCompile(`^[0-9]{1,2}:`)
	clockEnd    = regexp.MustCompile(`:[0-9]{2}$`)
	offsetEnd   = regexp.MustCompile(`[0-9](?:Z|[+-][0-9]{2}(?::?[0-9]{2})?)$`)
	clockNext   = regexp.MustCompile(`^:[0-9]`)
	// joined is what makes a date a part of something else, such as 2012-03-01-04 or 2012-01-31T10:61:00.
	joined   = regexp.MustCompile(`^(?:-[0-9]|T[0-9])`)
	nextDate = regexp.MustCompile(`^-[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	fracPart = regexp.MustCompile(`^\.[0-9]+`)
	fracZone = regexp.MustCompile(`^(?:Z|[+-](?:0[0-9]|1[0-4])(?::?[0-5][0-9])?)`)
)

// finder finds the values of some formats in a text.
type finder struct {
	iso      bool
	patterns []*regexp.Regexp
}

func newFinder(formats []string, names map[string]string, iso bool) finder {
	f := finder{iso: iso}
	seconds := `[0-5][0-9]`
	if !iso {
		seconds = `(?:[0-5][0-9]|60)`
	}
	for _, format := range formats {
		var pattern strings.Builder
		rest := format
		for _, at := range inputSpecs.FindAllString(rest, -1) {
			text, after, _ := strings.Cut(rest, at)
			part := specPatterns[at]
			switch at {
			case "%S":
				part = seconds
			case "%T":
				part = specPatterns["%H"] + ":" + specPatterns["%M"] + ":" + seconds
			}
			pattern.WriteString(regexp.QuoteMeta(text) + part + names[at])
			rest = after
		}
		f.patterns = append(f.patterns, regexp.MustCompile("^"+pattern.String()+regexp.QuoteMeta(rest)))
	}
	return f
}

// fractionalTail reports the length of a fractional-second suffix after a clock value.
// It includes any attached offset, and returns 0 when none is present.
func fractionalTail(value, after string) int {
	if !clockEnd.MatchString(value) || offsetEnd.MatchString(value) {
		return 0
	}
	frac := fracPart.FindString(after)
	if frac == "" {
		return 0
	}
	tail := after[len(frac):]
	if !nextDate.MatchString(tail) {
		if z := fracZone.FindString(tail); z != "" {
			last, _ := utf8.DecodeLastRuneInString(z)
			first, _ := utf8.DecodeRuneInString(tail[len(z):])
			if !continues(last, first) {
				frac += z
			}
		}
	}
	return len(frac)
}

// at returns the longest value at the start of rest, formatted for dateadd.
// For an unsupported fractional timestamp, skip covers the whole token so no shorter candidate matches it.
func (f finder) at(before, rest string) (size int, value string, skip int) {
	for _, pattern := range f.patterns {
		m := pattern.FindStringSubmatchIndex(rest)
		if m == nil || !starts(before, rest[:m[1]]) {
			continue
		}
		// An invalid offset such as +05:60 must not match the short form +05.
		if !f.iso && len(m) > 2 && m[3] == m[1] && clockNext.MatchString(rest[m[1]:]) {
			continue
		}
		if tail := fractionalTail(rest[:m[1]], rest[m[1]:]); tail > 0 {
			skip = max(skip, m[1]+tail)
			continue
		}
		if m[1] <= size || !f.ends(rest[:m[1]], rest[m[1]:]) {
			continue
		}
		size, value = m[1], rest[:m[1]]
		if len(m) > 2 && m[2] >= 0 {
			// dateadd moves the time by a short offset such as -05, but does not read past it.
			minutes := "00"
			if m[4] >= 0 {
				minutes = rest[m[4]:m[5]]
			}
			value = rest[:m[3]] + ":" + minutes + rest[max(m[3], m[5]):m[1]]
		}
	}
	if skip > size {
		return 0, "", skip
	}
	return size, value, 0
}

// starts reports whether a value is not the end of a longer number, time, or name.
func starts(before, value string) bool {
	if clockStart.MatchString(value) && clockBefore.MatchString(before) {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(before)
	first, _ := utf8.DecodeRuneInString(value)
	return !continues(last, first)
}

// ends reports whether a value is not the start of a longer number, time, or name.
func (f finder) ends(value, after string) bool {
	last, _ := utf8.DecodeLastRuneInString(value)
	first, _ := utf8.DecodeRuneInString(after)
	if continues(last, first) || clockEnd.MatchString(value) && !offsetEnd.MatchString(value) && clockNext.MatchString(after) {
		return false
	}
	return !f.iso || strings.Contains(value, ":") || !joined.MatchString(after) || nextDate.MatchString(after)
}

// unspaced are the scripts whose words follow each other without a space, or take endings after a date.
var unspaced = []*unicode.RangeTable{
	unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar, unicode.Tibetan,
}

// continues reports whether two characters belong to one number or one word.
func continues(a, b rune) bool {
	// U+200C and U+200D join letters inside a word, such as in Persian and Malayalam.
	letter := func(r rune) bool {
		return unicode.In(r, unicode.L, unicode.M, unicode.Join_Control) && !unicode.In(r, unspaced...)
	}
	return unicode.IsDigit(a) && unicode.IsDigit(b) || letter(a) && letter(b)
}

// place is where a value stands in a text.
type place struct{ line, start, end int }

func (f finder) all(text string) (places []place, values []string) {
	for i, line := range strings.Split(text, "\n") {
		for at := 0; at < len(line); {
			var size, skip int
			var value string
			if !f.iso || line[at] >= '0' && line[at] <= '9' {
				size, value, skip = f.at(line[max(at-4, 0):at], line[at:])
			}
			if size > 0 {
				// A space around the value stays in the text.
				text := line[at : at+size]
				start := at + size - len(strings.TrimLeft(text, " "))
				places, values = append(places, place{i, start, at + len(strings.TrimRight(text, " "))}), append(values, value)
			}
			at += max(size, skip, 1)
		}
	}
	return places, values
}
