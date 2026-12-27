package client

import (
	"encoding/json"
	"strconv"
	"strings"
)

// decoder reads the answer of a search. The exit says whether ripgrep found something: 0, 1, or 2 after an error about a file.
type decoder func(text string, exit int) (Found, bool)

// agrees compares a count with the exit. An error about one file hides the difference between 0 and 1.
func agrees(count, exit int) bool { return exit == 2 || (count == 0) == (exit == 1) }

func quiet(text string, exit int) (Found, bool) {
	f := Found{Entries: []Entry{}}
	if exit == 0 {
		f.Count = 1
	}
	return f, text == ""
}

func paths(text string, exit int) (Found, bool) {
	f := Found{Entries: []Entry{}}
	for text != "" {
		path, rest, ok := strings.Cut(text, "\x00")
		if !ok || path == "" {
			return f, false
		}
		f.Entries = append(f.Entries, Entry{Path: shown(path), raw: path})
		text = rest
	}
	f.Count = len(f.Entries)
	return f, agrees(f.Count, exit)
}

// rest reads a list that can be empty with each exit. ripgrep gives 0 and no name when only binary files have no match.
func rest(text string, _ int) (Found, bool) { return paths(text, 2) }

func counts(text string, exit int) (Found, bool) {
	f := Found{Entries: []Entry{}}
	for text != "" {
		path, rest, ok := strings.Cut(text, "\x00")
		value, tail, ended := strings.Cut(rest, "\n")
		n, err := strconv.Atoi(value)
		if !ok || !ended || path == "" || err != nil || n <= 0 {
			return f, false
		}
		f.Count += n
		f.Entries = append(f.Entries, Entry{Path: shown(path), Count: &n})
		text = tail
	}
	return f, agrees(f.Count, exit)
}

// words is a text of ripgrep. Bytes holds it in base64 when it is not UTF-8.
type words struct {
	Text  *string
	Bytes []byte
}

func (w words) read() (string, bool) {
	if w.Text != nil {
		return *w.Text, true
	}
	return strings.ToValidUTF8(string(w.Bytes), "\uFFFD"), w.Bytes != nil
}

type event struct {
	Type string
	Data struct {
		Path, Lines words
		Line        int `json:"line_number"`
		Stats       *struct {
			Lines   *int `json:"matched_lines"`
			Matches *int
			Files   *int `json:"searches"`
			Bytes   *int `json:"bytes_searched"`
		}
	}
}

// events reads the JSON lines of a search. keep adds each matching line to the answer.
func events(keep bool) decoder {
	return func(text string, exit int) (Found, bool) {
		f := Found{Entries: []Entry{}}
		for line := range strings.Lines(text) {
			var e event
			if f.Totals != nil || json.Unmarshal([]byte(line), &e) != nil {
				return f, false
			}
			switch e.Type {
			case "begin", "end":
			case "match":
				path, ok := e.Data.Path.read()
				found, given := e.Data.Lines.read()
				if !ok || !given || keep && e.Data.Line < 1 {
					return f, false
				}
				path = shown(path)
				f.Count++
				if keep {
					found = strings.TrimSuffix(strings.TrimSuffix(found, "\n"), "\r")
					f.Entries = append(f.Entries, Entry{Path: path, Line: &e.Data.Line, Text: &found})
				}
			case "summary":
				st := e.Data.Stats
				if st == nil || st.Lines == nil || st.Matches == nil || st.Files == nil || st.Bytes == nil {
					return f, false
				}
				f.Totals = &Totals{*st.Lines, *st.Matches, *st.Files, *st.Bytes}
			default:
				return f, false
			}
		}
		return f, f.Totals != nil && f.Totals.Lines == f.Count && agrees(f.Count, exit)
	}
}

func adapters(text string) ([]string, bool) {
	rest, ok := strings.CutPrefix(text, "Adapters:\n")
	var list []string
	for line := range strings.Lines(rest) {
		if name, found := strings.CutPrefix(line, " - **"); found {
			name, closed := strings.CutSuffix(name, "**\n")
			ok = ok && closed && name != ""
			list = append(list, name)
		}
	}
	return list, ok && len(list) > 0
}

func types(text string) ([]string, bool) {
	var list []string
	for line := range strings.Lines(text) {
		name, globs, ok := strings.Cut(line, ": ")
		if !ok || name == "" || !strings.HasSuffix(globs, "\n") {
			return nil, false
		}
		list = append(list, strings.TrimSuffix(line, "\n"))
	}
	return list, len(list) > 0
}

func schema(text string) (map[string]any, bool) {
	var s map[string]any
	if json.Unmarshal([]byte(text), &s) != nil || s["title"] != "rga configuration" {
		return nil, false
	}
	properties, ok := s["properties"].(map[string]any)
	return s, ok && len(properties) > 0
}
