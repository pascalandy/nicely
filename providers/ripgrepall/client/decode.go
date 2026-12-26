package client

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

func decode(job, s string, exit int) (Result, bool) {
	r := Result{Entries: []string{}}
	if !utf8.ValidString(s) {
		return r, false
	}
	switch job {
	case "schema":
		var schema struct {
			Title      string
			Properties map[string]json.RawMessage
		}
		if json.Unmarshal([]byte(s), &schema) != nil || schema.Title != "rga configuration" || len(schema.Properties) == 0 {
			return r, false
		}
		r.Entries = append(r.Entries, strings.TrimSpace(s))
		r.Count = len(schema.Properties)
	case "types", "adapters":
		if !strings.HasSuffix(s, "\n") || job == "adapters" && !strings.HasPrefix(s, "Adapters:\n") {
			return r, false
		}
		for line := range strings.SplitSeq(strings.TrimSuffix(s, "\n"), "\n") {
			if job == "adapters" {
				if !strings.HasPrefix(line, " - ") {
					continue
				}
				if !strings.HasPrefix(line, " - **") || !strings.HasSuffix(line, "**") || len(line) <= 7 {
					return r, false
				}
				line = line[5 : len(line)-2]
			} else if name, globs, ok := strings.Cut(line, ": "); !ok || name == "" || globs == "" {
				return r, false
			}
			r.Entries = append(r.Entries, line)
		}
		r.Count = len(r.Entries)
		return r, r.Count > 0
	case "exists":
		if exit == 0 {
			r.Count = 1
		}
		return r, s == ""
	case "search", "stats":
		return events(job, s, exit)
	default:
		for s != "" {
			path, rest, ok := strings.Cut(s, "\x00")
			if !ok || path == "" {
				return r, false
			}
			s = rest
			if job == "count" || job == "occurrences" {
				value, tail, ok := strings.Cut(s, "\n")
				n, err := strconv.Atoi(value)
				if !ok || err != nil || n <= 0 {
					return r, false
				}
				r.Count += n
				path += ": " + value
				s = tail
			} else {
				r.Count++
			}
			r.Entries = append(r.Entries, path)
		}
	}
	return r, (r.Count == 0) == (exit == 1)
}

type event struct {
	Type string
	Data struct {
		Path, Lines struct{ Text *string }
		Line        int `json:"line_number"`
		Stats       struct {
			Lines   *int `json:"matched_lines"`
			Matches *int
			Files   *int `json:"searches"`
			Bytes   *int `json:"bytes_searched"`
		}
	}
}

func events(job, s string, exit int) (Result, bool) {
	r := Result{Entries: []string{}}
	if !strings.HasSuffix(s, "\n") {
		return r, false
	}
	open, done := false, false
	for line := range strings.SplitSeq(strings.TrimSuffix(s, "\n"), "\n") {
		var e event
		if done || json.Unmarshal([]byte(line), &e) != nil {
			return r, false
		}
		d := e.Data
		switch e.Type {
		case "begin":
			if open || d.Path.Text == nil {
				return r, false
			}
			open = true
		case "end":
			if !open {
				return r, false
			}
			open = false
		case "match":
			if !open || d.Path.Text == nil || d.Lines.Text == nil {
				return r, false
			}
			r.Count++
			if job == "search" {
				if d.Line < 1 {
					return r, false
				}
				r.Entries = append(r.Entries, fmt.Sprintf("%s:%d:%s", *d.Path.Text, d.Line, strings.TrimSuffix(*d.Lines.Text, "\n")))
			}
		case "summary":
			st := d.Stats
			if open || st.Lines == nil || *st.Lines != r.Count || st.Matches == nil || st.Files == nil || st.Bytes == nil {
				return r, false
			}
			r.Matches, r.Files, r.Bytes = *st.Matches, *st.Files, *st.Bytes
			done = true
		default:
			return r, false
		}
	}
	return r, done && (r.Count == 0) == (exit == 1) && r.Matches >= 0 && r.Files >= 0 && r.Bytes >= 0
}
