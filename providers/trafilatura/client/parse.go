package client

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
)

// Metadata holds deterministic article metadata extracted from a structured
// Trafilatura document, excluding dynamic generation dates such as filedate.
type Metadata struct {
	Title  string `json:"title,omitempty"`
	Author string `json:"author,omitempty"`
	Date   string `json:"date,omitempty"`
}

type parsedDocument struct {
	Text     string
	Metadata *Metadata
}

func buildMetadata(title, author, date string) *Metadata {
	m := Metadata{
		Title:  strings.TrimSpace(title),
		Author: strings.TrimSpace(author),
		Date:   strings.TrimSpace(date),
	}
	if m.Title == "" && m.Author == "" && m.Date == "" {
		return nil
	}
	return &m
}

func csvField(v string) string {
	if v == "null" {
		return ""
	}
	return v
}

// parseDocument validates the serialized Trafilatura document for format and
// returns its extracted main-article text (excluding comments) and any
// deterministic metadata (title, author, publication date). It returns ok=false
// when the output is malformed, truncated, or missing its required container.
func parseDocument(format, s string) (parsedDocument, bool) {
	switch format {
	case "json":
		var doc struct {
			Text   *string `json:"text"`
			Title  string  `json:"title"`
			Author string  `json:"author"`
			Date   string  `json:"date"`
		}
		if json.Unmarshal([]byte(s), &doc) != nil || doc.Text == nil {
			return parsedDocument{}, false
		}
		return parsedDocument{
			Text:     *doc.Text,
			Metadata: buildMetadata(doc.Title, doc.Author, doc.Date),
		}, true
	case "csv":
		r := csv.NewReader(strings.NewReader(s))
		r.Comma = '\t'
		rows, err := r.ReadAll()
		if err != nil || len(rows) != 1 || len(rows[0]) != 18 {
			return parsedDocument{}, false
		}
		row := rows[0]
		// Trafilatura 2.4.0 xmltocsv columns: 4=title, 6=date, 7=posttext, 11=author, 17=filedate (excluded).
		return parsedDocument{
			Text:     csvField(row[7]),
			Metadata: buildMetadata(csvField(row[4]), csvField(row[11]), csvField(row[6])),
		}, true
	case "html", "xml", "xmltei":
		return parseMarkup(format, s)
	default:
		return parsedDocument{Text: s}, true
	}
}

func parseMarkup(format, s string) (parsedDocument, bool) {
	root := map[string]string{"html": "html", "xml": "doc", "xmltei": "TEI"}[format]
	body := "body"
	if format == "xml" {
		body = "main"
	}
	d := xml.NewDecoder(strings.NewReader(s))
	if format == "html" {
		d.Entity = xml.HTMLEntity
	}
	var (
		blocks              []string
		current             strings.Builder
		path                []string
		title, author, date string
		metaField           string
		metaDepth           int
		metaBuf             strings.Builder
		inside, roots, skip int
		seenBody            bool
	)
	flush := func() {
		if trimmed := strings.TrimSpace(current.String()); trimmed != "" {
			blocks = append(blocks, trimmed)
		}
		current.Reset()
	}
	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			if roots != 1 || len(path) != 0 || !seenBody {
				return parsedDocument{}, false
			}
			return parsedDocument{
				Text:     strings.Join(blocks, "\n"),
				Metadata: buildMetadata(title, author, date),
			}, true
		}
		if err != nil {
			return parsedDocument{}, false
		}
		switch v := token.(type) {
		case xml.StartElement:
			if len(path) == 0 {
				roots++
				if v.Name.Local != root {
					return parsedDocument{}, false
				}
				if format == "xml" {
					title = attr(v, "title")
					author = attr(v, "author")
					date = attr(v, "date")
				}
			}
			if inside > 0 && skip == 0 && !isInlineTag(v.Name.Local) {
				flush()
			}
			path = append(path, v.Name.Local)
			depth := len(path)
			if format == "html" && pathIs(path, "html", "head", "meta") {
				switch attr(v, "name") {
				case "title":
					if title == "" {
						title = attr(v, "content")
					}
				case "author":
					if author == "" {
						author = attr(v, "content")
					}
				case "date":
					if date == "" {
						date = attr(v, "content")
					}
				}
			}
			if format == "xmltei" && metaDepth == 0 {
				switch {
				case pathIs(path, "TEI", "teiHeader", "fileDesc", "titleStmt", "title") && attr(v, "type") == "main" && title == "":
					metaField, metaDepth = "title", depth
				case pathIs(path, "TEI", "teiHeader", "fileDesc", "titleStmt", "author") && author == "":
					metaField, metaDepth = "author", depth
				case pathIs(path, "TEI", "teiHeader", "fileDesc", "sourceDesc", "biblFull", "publicationStmt", "date") && attr(v, "type") != "download" && date == "":
					metaField, metaDepth = "date", depth
				}
			}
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
			depth := len(path)
			if depth == metaDepth {
				val := strings.TrimSpace(metaBuf.String())
				switch metaField {
				case "title":
					title = val
				case "author":
					author = val
				case "date":
					date = val
				}
				metaField, metaDepth = "", 0
				metaBuf.Reset()
			}
			if inside > 0 && skip == 0 && !isInlineTag(v.Name.Local) {
				flush()
			}
			if depth == skip {
				skip = 0
			}
			if depth == inside {
				inside = 0
			}
			path = path[:depth-1]
		case xml.CharData:
			if len(path) == 0 && len(bytes.TrimSpace(v)) > 0 {
				return parsedDocument{}, false
			}
			if metaDepth > 0 {
				metaBuf.Write(v)
			}
			if inside > 0 && skip == 0 {
				current.Write(v)
			}
		}
	}
}

func pathIs(path []string, want ...string) bool {
	return slices.Equal(path, want)
}

func isInlineTag(name string) bool {
	switch name {
	case "a", "abbr", "b", "cite", "code", "del", "em", "hi", "i", "mark", "q", "ref", "s", "small", "span", "strong", "sub", "sup", "time", "u":
		return true
	default:
		return false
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
