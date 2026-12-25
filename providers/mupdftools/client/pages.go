package client

import (
	"regexp"
	"strconv"
	"strings"
)

var pageRange = regexp.MustCompile(`^(N|[0-9]{1,9})(?:-(N|[0-9]{1,9}))?$`)

// countPages returns the number of pages that a selection names in a document.
// mutool moves a page past the end to the last page without a word, so the client refuses it first.
func countPages(selection string, d Document) (int, error) {
	if selection == "" {
		return d.Pages, nil
	}
	total := 0
	for part := range strings.SplitSeq(selection, ",") {
		match := pageRange.FindStringSubmatch(part)
		if match == nil {
			return 0, &UsageError{"pages", "invalid page selection: " + selection}
		}
		first, err := pageNumber(match[1], d)
		if err != nil {
			return 0, err
		}
		last := first
		if match[2] != "" {
			if last, err = pageNumber(match[2], d); err != nil {
				return 0, err
			}
		}
		total += max(first, last) - min(first, last) + 1
	}
	return total, nil
}

func pageNumber(text string, d Document) (int, error) {
	if text == "N" {
		return d.Pages, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > d.Pages {
		return 0, &Error{CodePageOutOfRange, text}
	}
	return n, nil
}

// pageArgs returns the page argument of a run, or none for every page.
func pageArgs(selection string) []string {
	if selection == "" {
		return nil
	}
	return []string{selection}
}

// risingPages turns each falling range around, because mutool info skips it without a word.
func risingPages(selection string) string {
	parts := strings.Split(selection, ",")
	for i, part := range parts {
		first, last, ranged := strings.Cut(part, "-")
		a, _ := strconv.Atoi(first)
		b, _ := strconv.Atoi(last)
		if ranged && last != "N" && (first == "N" || a > b) {
			parts[i] = last + "-" + first
		}
	}
	return strings.Join(parts, ",")
}
