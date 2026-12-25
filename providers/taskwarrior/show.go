package taskwarrior

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// lists are the keys of an answer that hold one line per item. The other keys print as one line each.
var lists = map[string][]string{
	"tasks": {"id", "status", "project", "description", "uuid"}, "rows": nil, "settings": {"name", "value"},
	"contexts": {"name", "active", "read", "write"}, "journal": {"date", "changes"},
	"lines": nil, "values": nil, "ids": nil, "uuids": nil, "details": nil, "plan": nil, "pending_checks": {"message"},
}

// show prints an answer for a human. Text of a task never reaches the terminal with control characters.
func show(call provider.Call, data fields) {
	for _, key := range slices.Sorted(maps.Keys(data)) {
		value := data[key]
		if value == nil || value == "" || key == "uuids" && data["tasks"] != nil || key == "plan" {
			continue
		}
		columns, listed := lists[key]
		if checks, ok := value.([]provider.PendingCheck); ok {
			for _, c := range checks {
				line(call, c.Message)
			}
			continue
		}
		items, ok := value.([]any)
		if !listed || !ok {
			line(call, key, cell(value))
			continue
		}
		for _, item := range items {
			row, ok := item.(map[string]any)
			if !ok {
				line(call, fmt.Sprint(item))
				continue
			}
			names := columns
			if names == nil {
				names = slices.Sorted(maps.Keys(row))
			}
			var cells []string
			for _, name := range names {
				cells = append(cells, cell(row[name]))
			}
			line(call, cells...)
		}
	}
}

func cell(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = cell(x)
		}
		return strings.Join(parts, "; ")
	case map[string]any:
		var parts []string
		for _, key := range slices.Sorted(maps.Keys(v)) {
			parts = append(parts, key+"="+cell(v[key]))
		}
		return strings.Join(parts, " ")
	case string:
		return i18n.Clip(v)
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
	provider.PrintLine(call, call.Printer.T("taskwarrior.text.line", fields{"Line": text}))
}
