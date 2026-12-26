package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"slices"
	"strings"
	"unicode/utf8"
)

type entry struct {
	Title *string
	UUID  string
	Type  string
	Items []entry
}

func valid(rows []entry, grouped bool) bool {
	if rows == nil || grouped && len(rows) != 8 {
		return false
	}
	for _, r := range rows {
		if r.Title == nil {
			return false
		}
		if grouped {
			if !valid(r.Items, false) {
				return false
			}
		} else if r.UUID == "" || r.Type == "" {
			return false
		}
	}
	return true
}

func (r *Result) decode(mode string, b []byte, view string) bool {
	if !utf8.Valid(b) || !bytes.HasSuffix(b, []byte("\n")) {
		return false
	}
	switch mode {
	case "json":
		var rows []entry
		if json.Unmarshal(b, &rows) != nil || !valid(rows, view == "all") {
			return false
		}
		if json.Unmarshal(b, &r.Items) != nil {
			return false
		}
		r.Count = len(rows)
	case "csv":
		reader := csv.NewReader(bytes.NewReader(b))
		reader.Comma = ';'
		rows, err := reader.ReadAll()
		if err != nil || len(rows) < r.Count+1 && r.Count > 0 || len(rows) > 0 && !slices.Contains(rows[0], "title") || !bytes.HasSuffix(b, []byte("\r\n\n")) {
			return false
		}
	case "opml":
		var doc struct {
			XMLName xml.Name `xml:"opml"`
			Body    *struct {
				Outlines []struct {
					Text *string `xml:"text,attr"`
				} `xml:"outline"`
			} `xml:"body"`
		}
		if xml.Unmarshal(b, &doc) != nil || doc.Body == nil || len(doc.Body.Outlines) != r.Count || !bytes.HasSuffix(bytes.TrimSpace(b), []byte("</opml>")) {
			return false
		}
		for _, o := range doc.Body.Outlines {
			if o.Text == nil {
				return false
			}
		}
	case "gantt":
		if !strings.HasPrefix(string(b), "gantt\n  dateFormat  YYYY-MM-DD\n  title       Things To-Dos\n  excludes    weekends\n") || !bytes.HasSuffix(b, []byte("\n\n")) {
			return false
		}
	}
	r.Content = string(b)
	r.Format = mode
	return true
}
