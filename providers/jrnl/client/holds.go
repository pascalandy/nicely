package client

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// holds proves that an export has every selected entry in order, with its whole title and body.
func holds(format string, content []byte, entries []Entry) bool {
	switch format {
	case "json":
		found, err := decodeEntries(content)
		return err == nil && same(found, entries)
	case "one-json":
		var raw rawEntry
		if json.Unmarshal(content, &raw) != nil {
			return false
		}
		e, ok := raw.entry()
		return ok && same([]Entry{e}, entries)
	case "xml":
		return holdsXML(content, entries)
	}
	// A file of split holds one entry in the same form.
	format = strings.TrimPrefix(format, "one-")
	rest := plain(string(content), format)
	for _, e := range entries {
		var ok bool
		if rest, ok = after(rest, e, format); !ok {
			return false
		}
	}
	return true
}

func same(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key() != b[i].key() {
			return false
		}
	}
	return true
}

// plain removes what jrnl changes in an export: the indent, and in Markdown and YAML the level of a heading.
func plain(text, format string) string {
	marks := "#"
	if format == "text" || format == "xml" {
		marks = ""
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), marks))
	}
	return strings.Join(lines, "\n")
}

// after finds the title and each line of the body, and returns the text behind them.
func after(text string, e Entry, format string) (string, bool) {
	wanted := []string{e.Title}
	for line := range strings.Lines(e.Body) {
		line = strings.TrimSpace(line)
		if format != "text" && line != "" && (strings.Trim(line, "=") == "" || strings.Trim(line, "-") == "") {
			// Markdown and YAML turn an underlined heading into one with number signs.
			continue
		}
		if format == "yaml" && onlyTags(line, e.Tags) {
			// YAML keeps such a line in its own field for tags.
			continue
		}
		wanted = append(wanted, plain(line, format))
	}
	for _, line := range wanted {
		at := strings.Index(text, line)
		if at < 0 {
			return "", false
		}
		text = text[at+len(line):]
	}
	return text, true
}

func onlyTags(line string, tags []string) bool {
	known := map[string]bool{}
	for _, tag := range tags {
		known[tag] = true
	}
	words := strings.Fields(line)
	for _, word := range words {
		if !known[strings.ToLower(word)] {
			return false
		}
	}
	return len(words) > 0
}

func holdsXML(content []byte, entries []Entry) bool {
	var root struct {
		XMLName xml.Name `xml:"journal"`
		Entries []struct {
			Date string `xml:"date,attr"`
			Text string `xml:",chardata"`
			Tags []struct {
				Name string `xml:"name,attr"`
			} `xml:"tag"`
		} `xml:"entries>entry"`
	}
	d := xml.NewDecoder(bytes.NewReader(content))
	if d.Decode(&root) != nil || len(root.Entries) != len(entries) {
		return false
	}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if text, ok := token.(xml.CharData); err != nil || !ok || len(bytes.TrimSpace(text)) != 0 {
			return false
		}
	}
	for i, got := range root.Entries {
		_, ok := after(plain(got.Text, "xml"), entries[i], "xml")
		if !ok || !strings.HasPrefix(got.Date, entries[i].Date+"T"+entries[i].Time) || len(got.Tags) != len(entries[i].Tags) {
			return false
		}
	}
	return true
}
