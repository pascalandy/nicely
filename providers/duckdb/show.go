package duckdb

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/duckdb/client"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// show prints the answer of a read command. Text of a database never reaches the terminal with control characters.
func show(call provider.Call, res any) {
	switch r := res.(type) {
	case client.Rows:
		line(call, r.Columns...)
		for _, row := range r.Rows {
			var cells []string
			for _, name := range r.Columns {
				cells = append(cells, cell(row[name]))
			}
			line(call, cells...)
		}
		total(call, r.Count)
	case client.Schema:
		for s := range strings.Lines(r.SQL) {
			line(call, strings.TrimSuffix(s, "\n"))
		}
	case client.Tables:
		for _, t := range r.Tables {
			line(call, t.Schema+"."+t.Name, t.Type)
		}
		total(call, r.Count)
	case client.Indexes:
		for _, x := range r.Indexes {
			line(call, x.Schema+"."+x.Name, x.Table)
		}
		total(call, r.Count)
	case client.Manual:
		for _, f := range r.Functions {
			line(call, f.Signature, f.Type)
			for _, s := range append([]string{f.Description}, f.Examples...) {
				if s != "" {
					line(call, "  "+s)
				}
			}
		}
		total(call, r.Count)
	}
}

func total(call provider.Call, count int) {
	provider.PrintLine(call, call.Printer.T("duckdb.text.total", fields{"Total": count}))
}

func cell(value any) string {
	switch v := value.(type) {
	case nil:
		return "NULL"
	case string:
		return i18n.Clip(v)
	case []any, map[string]any:
		raw, _ := json.Marshal(v)
		return i18n.Clip(string(raw))
	}
	return fmt.Sprint(value)
}

func line(call provider.Call, cells ...string) {
	text := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\t' || unicode.Is(unicode.Cf, r) {
			return unicode.ReplacementChar
		}
		return r
	}, strings.Join(cells, " | "))
	provider.PrintLine(call, call.Printer.T("duckdb.text.line", fields{"Line": text}))
}
