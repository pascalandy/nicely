package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// article validates the serialized Trafilatura document for format and returns
// its extracted main-article text (excluding comments). It returns ok=false
// when the output is malformed, truncated, or missing its required container.
func article(format, s string) (string, bool) {
	switch format {
	case "json":
		var doc struct {
			Text *string `json:"text"`
		}
		if json.Unmarshal([]byte(s), &doc) != nil || doc.Text == nil {
			return "", false
		}
		return *doc.Text, true
	case "csv":
		r := csv.NewReader(strings.NewReader(s))
		r.Comma = '\t'
		rows, err := r.ReadAll()
		if err != nil || len(rows) != 1 || len(rows[0]) != 18 {
			return "", false
		}
		if rows[0][7] == "null" {
			return "", true
		}
		return rows[0][7], true
	case "html", "xml", "xmltei":
		return markupArticle(format, s)
	default:
		return s, true
	}
}

func markupArticle(format, s string) (string, bool) {
	root := map[string]string{"html": "html", "xml": "doc", "xmltei": "TEI"}[format]
	body := "body"
	if format == "xml" {
		body = "main"
	}
	d := xml.NewDecoder(strings.NewReader(s))
	if format == "html" {
		d.Entity = xml.HTMLEntity
	}
	var text strings.Builder
	depth, inside, roots, skip := 0, 0, 0, 0
	seenBody := false
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			return text.String(), roots == 1 && depth == 0 && seenBody
		}
		if err != nil {
			return "", false
		}
		switch v := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if v.Name.Local != root {
					return "", false
				}
			}
			depth++
			if format == "html" && v.Name.Local == "section" && attr(v, "class") == "comments" && skip == 0 {
				skip = depth
			}
			isBody := (format == "xmltei" && v.Name.Local == "div" && attr(v, "type") == "entry") ||
				(format != "xmltei" && v.Name.Local == body)
			if isBody && inside == 0 {
				inside = depth
				seenBody = true
			}
		case xml.EndElement:
			if depth == skip {
				skip = 0
			}
			if depth == inside {
				inside = 0
			}
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) > 0 {
				return "", false
			}
			if inside > 0 && skip == 0 {
				text.Write(v)
			}
		}
	}
}

func attr(element xml.StartElement, name string) string {
	for _, a := range element.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
