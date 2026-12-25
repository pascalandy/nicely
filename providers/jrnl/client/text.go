package client

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// textLimit stays below the size that Linux allows for one argument of a program.
const textLimit = 100_000

// Text is a new entry as the caller gives it.
type Text struct {
	Body, Date string
	Starred    bool
}

func (t Text) argument() (string, error) {
	body := strings.TrimSpace(t.Body)
	if body == "" || len(body) > textLimit || !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return "", &UsageError{Field: "text", Detail: "the text is empty, is not UTF-8, or has more than 100,000 bytes"}
	}
	date := t.Date
	if date == "" || date == "now" {
		// jrnl reads now, but not now with a star.
		date = time.Now().Format(time.DateTime)
	}
	if strings.TrimSpace(date) != date || strings.HasPrefix(date, "-") || strings.Trim(date, "*") != date ||
		strings.Contains(date, ": ") || strings.ContainsAny(date, "\n\x00") || !utf8.ValidString(date) {
		return "", &UsageError{Field: "date", Detail: "--date has no form that jrnl reads"}
	}
	if t.Starred {
		// A star in the text would stay in the title of the file.
		date += " *"
	}
	// Without a date, jrnl would look for one in the text.
	return date + ": " + body, nil
}

// midnight finds the forms of 00:00 in --date.
var midnight = regexp.MustCompile(`(?i)(?:^|[^0-9:])(?:0?0:00(?::[0-9]{2})?|12(?::00){0,2} ?a\.?m\b)`)

// atMidnight removes the default time. jrnl takes midnight for a missing time, and then uses the default.
func (s settings) atMidnight() settings {
	s.hour, s.minute = 0, 0
	return s
}

var exactLine = regexp.MustCompile(`^\[([1-9][0-9]{3}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})\] x\n$`)

// exactDate lets jrnl read a date in a private journal of its own, without the star.
// Behind a star, jrnl cannot read forms such as 2026-03-04T10:30, and saves the entry as now. See sources/jrnl-starred-dates.txt.
func (s *session) exactDate(ctx context.Context, set settings, date string) (string, error) {
	if midnight.MatchString(date) {
		set = set.atMidnight()
	}
	set.timeFormat = "%Y-%m-%d %H:%M:%S"
	file := filepath.Join(s.dir, "date.txt")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		return "", &RuntimeError{Err: err}
	}
	config, err := s.config("date", set, map[string]any{"default": file})
	if err != nil {
		return "", err
	}
	if _, err := s.run(ctx, config, date+": x"); err != nil {
		return "", err
	}
	line, err := os.ReadFile(file)
	if err != nil {
		return "", &RuntimeError{Err: err}
	}
	match := exactLine.FindSubmatch(line)
	if match == nil {
		return "", &SubjectError{Code: CodeDateNotRead, Subject: date}
	}
	return string(match[1]), nil
}
