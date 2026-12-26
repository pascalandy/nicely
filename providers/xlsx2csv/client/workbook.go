// Package client checks workbook parts and runs xlsx2csv on a private snapshot.
package client

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"hash/crc32"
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
	review, position int
	rows             []rowCheck
}

func snapshot(input, dest string) ([]sheet, error) {
	f, err := os.Open(input)
	if err != nil {
		return nil, invalid
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(raw) > limit {
		return nil, invalid
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil || len(z.File) > 10000 {
		return nil, invalid
	}
	parts := map[string][]byte{}
	left := int64(2 * limit)
	for _, m := range z.File {
		if _, ok := parts[m.Name]; ok || m.Flags&1 != 0 || m.UncompressedSize64 > uint64(left) {
			return nil, invalid
		}
		r, err := m.Open()
		if err != nil {
			return nil, invalid
		}
		b, err := io.ReadAll(io.LimitReader(r, left+1))
		_ = r.Close()
		left -= int64(len(b))
		if err != nil || left < 0 || crc32.ChecksumIEEE(b) != m.CRC32 {
			return nil, invalid
		}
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
	if parts["[Content_Types].xml"] == nil || xml.Unmarshal(parts["xl/workbook.xml"], &book) != nil || len(book.Sheets) == 0 || xml.Unmarshal(parts["xl/_rels/workbook.xml.rels"], &links) != nil {
		return nil, invalid
	}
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
	for i := range book.Sheets {
		s := &book.Sheets[i]
		s.position = i + 1
		if s.Name == "" || s.ID == "" || !s.inspect(parts[targets[s.ID]], shared.Items) {
			return nil, invalid
		}
	}
	return book.Sheets, os.WriteFile(dest, raw, 0o600)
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
	width    int
	literals map[int]string
}

func (s *sheet) inspect(b []byte, shared []textValue) bool {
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
		case "worksheet":
			root = true
		case "row":
			var row struct {
				Index  int  `xml:"r,attr"`
				Hidden bool `xml:"hidden,attr"`
				Cells  []struct {
					Type    string    `xml:"t,attr"`
					Value   string    `xml:"v"`
					Formula *string   `xml:"f"`
					Ref     string    `xml:"r,attr"`
					Inline  textValue `xml:"is"`
				} `xml:"c"`
			}
			if d.DecodeElement(&row, &start) != nil || row.Index > 1048576 || len(row.Cells) > 16384 {
				return false
			}
			if row.Hidden {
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
				text := c.Inline
				if c.Type == "s" {
					index, err := strconv.Atoi(c.Value)
					if err != nil || index < 0 || index >= len(shared) {
						return false
					}
					text = shared[index]
				}
				if c.Formula != nil || c.Type == "e" || len(text.Runs) > 0 || ((c.Type == "" || c.Type == "n") && c.Value != "") {
					s.review++
				}
				if c.Type == "s" || c.Type == "inlineStr" || c.Type == "str" || c.Type == "b" {
					value := text.Text
					if len(text.Runs) > 0 {
						var b strings.Builder
						for _, run := range text.Runs {
							b.WriteString(run.Text)
						}
						value = b.String()
					}
					if c.Type == "str" {
						value = c.Value
					}
					if c.Type == "b" {
						if c.Value == "1" {
							value = "TRUE"
						} else {
							value = "FALSE"
						}
					}
					if check.literals == nil {
						check.literals = map[int]string{}
					}
					check.literals[col-1] = strings.ReplaceAll(value, "\r\n", "\n")
				}
			}
			s.rows = append(s.rows, check)
		}
	}
}
