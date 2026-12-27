package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
)

func (r Request) canSave() bool {
	switch r.Format {
	case "xlsx", "npy", "parquet", "arrow", "csv", "json", "jsonl", "jsonla", "tsv", "html", "sqlite", "rec", "lsv", "md", "jira", "fixed", "psv", "usv":
	default:
		return false
	}
	for i, row := range r.Rows {
		for _, v := range row {
			switch r.Format {
			case "xlsx":
				if strings.HasPrefix(v, "=") || v == "" || len([]rune(v)) > 32767 {
					return false
				}
			case "psv", "md", "jira":
				if strings.Contains(v, "|") || i == 0 && strings.HasSuffix(v, "_href") && r.Format != "psv" {
					return false
				}
				if r.Format != "psv" && strings.TrimSpace(v) != v {
					return false
				}
			case "usv":
				if strings.ContainsAny(v, "␟␞") {
					return false
				}
			case "fixed":
				if v == "" || strings.Contains(v, " ") || strings.TrimSpace(v) != v || len(v) != utf8.RuneCountInString(v) {
					return false
				}
			case "lsv", "rec":
				if strings.TrimSpace(v) != v || i == 0 && (strings.Contains(v, ":") || strings.HasPrefix(v, "#") || strings.HasPrefix(v, "%")) {
					return false
				}
			case "sqlite":
				if i == 0 && strings.ContainsAny(v, "\"[]\x60") {
					return false
				}
			}
		}
	}
	return true
}

func sqliteFile(b []byte) bool {
	if len(b) < 100 || !bytes.HasPrefix(b, []byte("SQLite format 3\x00")) {
		return false
	}
	size := int(binary.BigEndian.Uint16(b[16:]))
	if size == 1 {
		size = 65536
	}
	return size >= 512 && size&(size-1) == 0 && size*int(binary.BigEndian.Uint32(b[28:])) == len(b)
}

func sameRows(a, b [][]string) bool {
	return slices.EqualFunc(a, b, slices.Equal[[]string])
}

func objects(data []byte, rows [][]string, lines bool) bool {
	if len(rows) < 2 {
		return false
	}
	var records []json.RawMessage
	if lines {
		for line := range bytes.Lines(data) {
			records = append(records, line)
		}
	} else if len(bytes.TrimSpace(data)) > 0 && bytes.TrimSpace(data)[0] == '{' {
		records = []json.RawMessage{data}
	} else if json.Unmarshal(data, &records) != nil {
		return false
	}
	if len(records) != len(rows)-1 {
		return false
	}
	for i, b := range records {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		tok, err := dec.Token()
		if err != nil || tok != json.Delim('{') || !json.Valid(b) || len(rows[i+1]) != len(rows[0]) {
			return false
		}
		values := map[string]string{}
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return false
			}
			name, ok := key.(string)
			if !ok {
				return false
			}
			if _, dup := values[name]; dup {
				return false
			}
			var v any
			if dec.Decode(&v) != nil {
				return false
			}
			switch v.(type) {
			case string, json.Number, bool:
				values[name] = fmt.Sprint(v)
			default:
				return false
			}
		}
		if len(values) != len(rows[0]) {
			return false
		}
		for j, k := range rows[0] {
			if v, ok := values[k]; !ok || v != rows[i+1][j] {
				return false
			}
		}
	}
	return true
}

func (r Request) verify(ctx context.Context, call provider.Call, manifest []byte, dir string, data []byte) bool {
	if len(data) == 0 {
		return false
	}
	if binaryFormat(r.Format) {
		rows, err := localRows(ctx, call, manifest, r.Format, dir+"/result."+r.Format)
		return err == nil && sameRows(r.Rows, rows)
	}
	switch r.Format {
	case "sqlite":
		if !sqliteFile(data) {
			return false
		}
		rows, err := sqliteRows(ctx, call, manifest, dir+"/result.sqlite")
		return err == nil && sameRows(r.Rows, rows)
	case "json", "jsonl":
		return objects(data, r.Rows, r.Format == "jsonl")
	case "jsonla":
		rows, err := arrays(data)
		return err == nil && sameRows(r.Rows, rows)
	case "csv":
		rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
		return err == nil && sameRows(r.Rows, rows)
	default:
		return string(data) == r.render()
	}
}

func htmlCell(v string) string {
	var b strings.Builder
	for _, c := range strings.NewReplacer("&#39;", "&#x27;", "&#34;", "&quot;").Replace(html.EscapeString(v)) {
		if c > 127 {
			fmt.Fprintf(&b, "&#%d;", c)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func (r Request) render() string {
	var b strings.Builder
	widths := make([]int, len(r.Rows[0]))
	for _, row := range r.Rows {
		for j, v := range row {
			widths[j] = max(widths[j], len(v))
		}
	}
	switch r.Format {
	case "html":
		b.WriteString("<h2>input</h2><table id=\"input\">\n")
	case "rec":
		b.WriteString("\ufeff%rec: input\n")
	}
	for i, row := range r.Rows {
		switch r.Format {
		case "psv":
			b.WriteString(strings.Join(row, "|") + "\n")
		case "usv":
			b.WriteString(strings.Join(row, "␟") + "␞")
		case "lsv", "rec":
			if i == 0 {
				continue
			}
			for j, v := range row {
				fmt.Fprintf(&b, "%s: %s\n", r.Rows[0][j], v)
			}
			b.WriteByte('\n')
		case "fixed":
			for j, v := range row {
				fmt.Fprintf(&b, "%-*s ", widths[j], v)
			}
			b.WriteByte('\n')
		case "html":
			tag := "td"
			if i == 0 {
				tag = "th"
			}
			b.WriteString("<tr>")
			for _, v := range row {
				fmt.Fprintf(&b, "<%s>%s</%s>", tag, htmlCell(v), tag)
			}
			b.WriteString("</tr>\n")
		case "md", "jira":
			sep := "|"
			if i == 0 && r.Format == "jira" {
				sep = "||"
			}
			b.WriteString(sep)
			for _, v := range row {
				if r.Format == "md" {
					var esc strings.Builder
					for _, c := range v {
						if strings.ContainsRune("\\\x60*_{}[]()>#+-.!", c) {
							esc.WriteByte('\\')
						}
						esc.WriteRune(c)
					}
					v = esc.String()
				}
				fmt.Fprintf(&b, "%-20s%s", v, sep)
			}
			b.WriteByte('\n')
			if i == 0 && r.Format == "md" {
				b.WriteString("|" + strings.Repeat("--------------------|", len(row)) + "\n")
			}
		}
	}
	switch r.Format {
	case "md", "jira", "rec":
		b.WriteByte('\n')
	case "html":
		b.WriteString("</table>")
	}
	return b.String()
}
