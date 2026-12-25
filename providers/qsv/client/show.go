package client

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Writes reports that the operation makes a file or a folder of files.
func (o Op) Writes() bool { return !o.Kind.cache() && !o.Kind.reads() }

// Line returns one line of data as safe human text.
func Line(text string) string {
	var b strings.Builder
	for _, c := range strings.TrimRight(text, "\r") {
		if c == '\t' || strconv.IsGraphic(c) {
			b.WriteRune(c)
			continue
		}
		b.WriteString(strings.Trim(strconv.QuoteToASCII(string(c)), `"`))
	}
	return b.String()
}

// Summary names each fact of an answer that has no text of its own.
func Summary(data map[string]any) string {
	var parts []string
	for _, key := range slices.Sorted(maps.Keys(data)) {
		value, err := json.Marshal(data[key])
		if err == nil {
			parts = append(parts, key+"="+string(value))
		}
	}
	return strings.Join(parts, ", ")
}
