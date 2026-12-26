// Package client checks workbook parts and runs xlsx2csv on a private snapshot.
package client

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
)

const limit = 64 << 20

type sheet struct {
	Name             string `xml:"name,attr"`
	ID               string `xml:"id,attr"`
	State            string `xml:"state,attr"`
	hidden, position int
	rows             []rowCheck
}

func (o options) snapshot(input, dest string) ([]sheet, error) {
	f, err := os.Open(input)
	if err != nil {
		return nil, invalid
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err == nil && info.Size() > limit {
		return nil, tooLarge
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, invalid
	}
	if bytes.HasPrefix(raw, []byte("\xd0\xcf\x11\xe0")) {
		return nil, password
	}
	if !bytes.HasPrefix(raw, []byte("PK")) {
		return nil, notBook
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, cut
	}
	if len(z.File) > 10000 {
		return nil, invalid
	}
	parts := map[string][]byte{}
	left := int64(2 * limit)
	for _, m := range z.File {
		if _, ok := parts[m.Name]; ok {
			return nil, invalid
		}
		b, err := member(raw, m, left)
		if err != nil {
			return nil, err
		}
		left -= int64(len(b))
		if strings.HasSuffix(m.Name, ".xml") || strings.HasSuffix(m.Name, ".rels") {
			if !wellFormed(b) {
				return nil, invalid
			}
		}
		parts[m.Name] = b
	}
	var book struct {
		XMLName xml.Name `xml:"workbook"`
		Sheets  []sheet  `xml:"sheets>sheet"`
	}
	var links struct {
		Items []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if parts["[Content_Types].xml"] == nil || parts["xl/workbook.xml"] == nil {
		return nil, notBook
	}
	if xml.Unmarshal(parts["xl/workbook.xml"], &book) != nil || len(book.Sheets) == 0 || xml.Unmarshal(parts["xl/_rels/workbook.xml.rels"], &links) != nil {
		return nil, invalid
	}
	// Python looks up sheet paths literally, even when ../xl/ refers back to xl/.
	const rels = "xl/_rels/workbook.xml.rels"
	parts[rels] = bytes.ReplaceAll(parts[rels], []byte(`Target="../xl/`), []byte(`Target="/xl/`))
	targets := map[string]string{}
	for _, l := range links.Items {
		key := l.Target
		if !strings.HasPrefix(key, "/") {
			key = path.Join("xl", key)
		}
		targets[l.ID] = strings.TrimPrefix(key, "/")
	}
	var shared struct {
		Items []textValue `xml:"si"`
	}
	if b, ok := parts["xl/sharedStrings.xml"]; ok && xml.Unmarshal(b, &shared) != nil {
		return nil, invalid
	}
	styles := readStyles(parts["xl/styles.xml"])
	for i := range book.Sheets {
		s := &book.Sheets[i]
		s.position = i + 1
		if s.Name == "" || s.ID == "" || !s.inspect(parts[targets[s.ID]], shared.Items, styles, o) {
			return nil, invalid
		}
	}
	return book.Sheets, writeSnapshot(dest, z.File, parts)
}

// Reject DTDs and bound nesting before handing XML to a second parser.
func wellFormed(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	depth, roots := 0, 0
	for {
		tok, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF) && roots == 1 && depth == 0
		}
		switch tok.(type) {
		case xml.Directive:
			return false
		case xml.StartElement:
			if depth == 0 {
				roots++
			}
			depth++
			if depth > 256 {
				return false
			}
		case xml.EndElement:
			depth--
		}
	}
}

type textValue struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}
type rowCheck struct {
	width int
	cells []cellCheck
}

func (s *sheet) inspect(b []byte, shared []textValue, styles []string, o options) bool {
	d := xml.NewDecoder(bytes.NewReader(b))
	root := false
	for {
		tok, err := d.Token()
		if err != nil {
			return errors.Is(err, io.EOF) && root
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "worksheet", "chartsheet":
			root = true
		case "row":
			var row struct {
				Index  int  `xml:"r,attr"`
				Hidden bool `xml:"hidden,attr"`
				Cells  []struct {
					Style   int       `xml:"s,attr"`
					Type    string    `xml:"t,attr"`
					Value   *string   `xml:"v"`
					Formula *string   `xml:"f"`
					Ref     string    `xml:"r,attr"`
					Inline  textValue `xml:"is"`
				} `xml:"c"`
			}
			if d.DecodeElement(&row, &start) != nil || row.Index > 1048576 || len(row.Cells) > 16384 {
				return false
			}
			if row.Hidden && !o.on("include-hidden-rows") {
				s.hidden++
				continue
			}
			if len(row.Cells) == 0 {
				continue
			}
			check := rowCheck{}
			for _, c := range row.Cells {
				col := 0
				for _, ch := range c.Ref {
					if ch < 'A' || ch > 'Z' {
						break
					}
					col = col*26 + int(ch-'A') + 1
					if col > 16384 {
						return false
					}
				}
				if col == 0 {
					col = check.width + 1
				}
				check.width = max(check.width, col)
				value := ""
				if c.Value != nil {
					value = *c.Value
				}
				text := c.Inline
				if c.Type == "s" {
					index, err := strconv.Atoi(value)
					if err != nil || index < 0 || index >= len(shared) {
						return false
					}
					text = shared[index]
				}
				v := cellCheck{col: col - 1, ref: c.Ref, value: value, kind: c.Type}
				if v.ref == "" {
					v.ref = column(col) + strconv.Itoa(max(row.Index, len(s.rows)+1))
				}
				if c.Style >= 0 && c.Style < len(styles) {
					v.style = styles[c.Style]
				}
				if c.Formula != nil && (c.Value == nil || value == "" && c.Type != "str") {
					v.kind = "uncached"
				} else if c.Type == "s" || c.Type == "inlineStr" {
					v.value = text.Text
					if len(text.Runs) > 0 {
						var b strings.Builder
						for _, run := range text.Runs {
							b.WriteString(run.Text)
						}
						v.value = b.String()
					}
				} else if c.Type == "b" {
					if value == "1" {
						v.value = "TRUE"
					} else {
						v.value = "FALSE"
					}
				}
				v.value = strings.ReplaceAll(v.value, "_x000D_\n", "\n")
				v.value = strings.ReplaceAll(v.value, "\r\n", "\n")
				check.cells = append(check.cells, v)
			}
			s.rows = append(s.rows, check)
		}
	}
}
