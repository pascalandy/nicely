package sqlite

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/sqlite/client"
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
	case client.Plan:
		for _, s := range r.Steps {
			line(call, strings.Repeat("  ", s.Depth)+s.Detail)
		}
	case client.Advice:
		if r.Count == 0 {
			provider.PrintLine(call, call.Printer.T("sqlite.text.no_index"))
		}
		for _, s := range slices.Concat(r.Indexes, r.Plan) {
			line(call, s)
		}
	case client.Schema:
		for s := range strings.Lines(r.SQL) {
			line(call, strings.TrimSuffix(s, "\n"))
		}
	case client.Tables:
		for _, t := range r.Tables {
			line(call, t.Name, t.Type)
		}
		total(call, r.Count)
	case client.Indexes:
		for _, x := range r.Indexes {
			line(call, x.Name, x.Table)
		}
		total(call, r.Count)
	case client.Members:
		for _, m := range r.Members {
			line(call, m.Name, call.Printer.Size(m.Size))
		}
		total(call, r.Count)
	case client.Lint:
		for _, m := range r.Missing {
			line(call, m.SQL, m.Parent)
		}
		total(call, r.Count)
	case client.Check:
		provider.PrintLine(call, call.Printer.T("sqlite.text.valid"))
	case client.Hash:
		line(call, r.Hash)
	case fields:
		for _, key := range slices.Sorted(maps.Keys(r)) {
			if spaces, ok := r[key].([]client.Space); ok {
				for _, s := range spaces {
					line(call, s.Name, call.Printer.Size(s.Bytes))
				}
				continue
			}
			line(call, key, cell(r[key]))
		}
	}
}

func total(call provider.Call, count int) {
	provider.PrintLine(call, call.Printer.T("sqlite.text.total", fields{"Total": count}))
}

func cell(value any) string {
	switch v := value.(type) {
	case nil:
		return "NULL"
	case string:
		return i18n.Clip(v)
	case json.Number:
		return v.String()
	}
	return fmt.Sprint(value)
}

func line(call provider.Call, cells ...string) {
	for i, c := range cells {
		cells[i] = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) && r != '\t' || unicode.Is(unicode.Cf, r) {
				return unicode.ReplacementChar
			}
			return r
		}, c)
	}
	provider.PrintLine(call, call.Printer.T("sqlite.text.line", fields{"Line": strings.Join(cells, " | ")}))
}
