package client

import (
	"os"
	"strings"
	"time"
)

func stamp(epoch int64) string { return time.Unix(epoch, 0).Format(time.RFC3339) }

// zone gives the time zone for a run that reads whole days. Watson and Go must agree on it.
func zone() (map[string]string, error) {
	name, set := os.LookupEnv("TZ")
	if !set {
		return map[string]string{}, nil
	}
	if name == "" {
		// Watson takes the zone of the system for an empty TZ, but the system itself takes UTC.
		return map[string]string{"TZ": "UTC"}, nil
	}
	if _, err := time.LoadLocation(strings.TrimPrefix(name, ":")); err != nil {
		return nil, &UsageError{Field: "zone", Detail: "unknown time zone: " + name}
	}
	return map[string]string{}, nil
}

// moment reads a time of the caller. Watson would drop an offset, so the client gives it UTC instead.
func moment(field, text string) (time.Time, error) {
	if _, err := zone(); err != nil {
		return time.Time{}, err
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil && t.Nanosecond() == 0 && inYears(t) {
		return t, nil
	}
	today := time.Now().Format(time.DateOnly) + " "
	for _, form := range []struct{ layout, before string }{
		{"2006-01-02 15:04:05", ""},
		{"2006-01-02 15:04", ""},
		{"2006-01-02T15:04:05", ""},
		{"2006-01-02T15:04", ""},
		{"2006-01-02 15:04:05", today},
		{"2006-01-02 15:04", today},
	} {
		whole := form.before + text
		t, err := time.ParseInLocation(form.layout, whole, time.Local)
		// A time inside the gap of a clock change does not exist, and Go would move it.
		if err == nil && t.Format(form.layout) == whole && inYears(t) {
			return t, nil
		}
	}
	return time.Time{}, &UsageError{Field: field, Detail: "not a time: " + text}
}

func inYears(t time.Time) bool { return t.UTC().Year() >= 1970 && t.UTC().Year() < 9999 }

func utc(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05") }

// day reads a date of a range. Watson rounds each end to the whole day.
func day(text string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, text)
	if err != nil || !inYears(t) {
		return t, &UsageError{Field: "day", Detail: "not a date: " + text}
	}
	return t, nil
}
