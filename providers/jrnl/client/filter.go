package client

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Filter selects entries. An empty field selects nothing away.
type Filter struct {
	From, To, On                           string
	Month, Day, Year, Limit                string
	Tags, ExcludeTags, Contains            []string
	MatchAll                               bool
	Starred, NotStarred, Tagged, NotTagged bool
}

// arguments checks each filter, because jrnl ignores a value that it cannot read and then returns every entry.
func (f Filter) arguments(symbols string) ([]string, error) {
	var args []string
	for _, d := range []struct{ field, flag, value string }{{"from", "-from", f.From}, {"to", "-to", f.To}, {"on", "-on", f.On}} {
		if d.value == "" {
			continue
		}
		// jrnl uses the year 9999 as a mark for a missing year.
		if day, err := time.Parse(time.DateOnly, d.value); err != nil || day.Year() < 1000 || day.Year() > 9998 {
			return nil, &UsageError{Field: "date_filter", Detail: "--" + d.field + " is no date"}
		}
		args = append(args, d.flag+"="+d.value)
	}
	numbers := map[string]int{"year": 2001, "month": 1, "day": 1}
	for _, n := range []struct {
		field, flag, value string
		low, high          int
	}{{"year", "-year", f.Year, 1000, 9998}, {"month", "-month", f.Month, 1, 12}, {"day", "-day", f.Day, 1, 31}, {"limit", "-n", f.Limit, 1, 1_000_000_000}} {
		if n.value == "" {
			continue
		}
		number, err := strconv.Atoi(n.value)
		if err != nil || number < n.low || number > n.high {
			return nil, &UsageError{Field: "number_filter", Detail: fmt.Sprintf("--%s is outside %d to %d", n.field, n.low, n.high)}
		}
		numbers[n.field] = number
		args = append(args, fmt.Sprintf("%s=%d", n.flag, number))
	}
	// jrnl builds one date from the three numbers, and fails when that day does not exist.
	if day := time.Date(numbers["year"], time.Month(numbers["month"]), numbers["day"], 0, 0, 0, 0, time.UTC); day.Day() != numbers["day"] {
		return nil, &UsageError{Field: "day_filter", Detail: "--month and --day name no day of the year"}
	}
	for _, s := range []struct {
		on    bool
		flags []string
	}{{f.MatchAll, []string{"-and"}}, {f.Starred, []string{"-starred"}}, {f.NotStarred, []string{"-not", "-starred"}}, {f.Tagged, []string{"-tagged"}}, {f.NotTagged, []string{"-not", "-tagged"}}} {
		if s.on {
			args = append(args, s.flags...)
		}
	}
	for _, text := range f.Contains {
		// jrnl looks for -not-starred and -not-tagged inside every argument.
		if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || strings.Contains(text, "-not-starred") || strings.Contains(text, "-not-tagged") {
			return nil, &UsageError{Field: "contains", Detail: "--contains has a text that jrnl cannot search"}
		}
		args = append(args, "-contains="+text)
	}
	for _, tag := range append(append([]string{}, f.ExcludeTags...), f.Tags...) {
		if utf8.RuneCountInString(tag) < 2 || tag[0] == '-' || !strings.ContainsRune(symbols, []rune(tag)[0]) || strings.ContainsFunc(tag, unicode.IsSpace) || strings.ContainsRune(tag, 0) || strings.Contains(tag, "-not-") {
			return nil, &UsageError{Field: "tag", Detail: "a tag starts with one of the characters " + symbols}
		}
	}
	for _, tag := range f.ExcludeTags {
		args = append(args, "-not="+tag)
	}
	return append(args, f.Tags...), nil
}
