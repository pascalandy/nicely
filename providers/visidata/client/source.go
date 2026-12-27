package client

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
)

func matchesTOML(data []byte, rows [][]string) bool {
	var fields map[string]any
	if len(rows) != 2 || len(rows[0]) != len(rows[1]) || toml.Unmarshal(data, &fields) != nil || len(fields) != len(rows[0]) {
		return false
	}
	for j, key := range rows[0] {
		switch v := fields[key].(type) {
		case string, int64, float64, bool:
			if fmt.Sprint(v) != rows[1][j] {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Require a complete sequence of fields in header order for each record.
// VisiData otherwise supplies empty values for missing fields.
func matchesRecords(format string, data []byte, rows [][]string) bool {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if format == "rec" {
		header, rest, found := strings.Cut(strings.TrimPrefix(text, "\ufeff"), "\n")
		if !found || !strings.HasPrefix(header, "%rec: ") || strings.TrimSpace(header[6:]) == "" {
			return false
		}
		text = strings.TrimLeft(rest, "\n")
	}
	records := strings.Split(strings.TrimRight(text, "\n"), "\n\n")
	if len(records) != len(rows)-1 {
		return false
	}
	for i, record := range records {
		lines := strings.Split(record, "\n")
		if len(lines) != len(rows[0]) || len(lines) != len(rows[i+1]) {
			return false
		}
		for j, line := range lines {
			key, value, ok := strings.Cut(line, ": ")
			if !ok || key == "" || strings.ContainsAny(key[:1], "#%") || key != rows[0][j] || value != rows[i+1][j] {
				return false
			}
		}
	}
	return true
}

// Fixed-width fields start at header words. Only space padding may
// separate them. A missing field or an extra word is ambiguous.
func matchesFixed(data []byte, rows [][]string) bool {
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	if len(lines) != len(rows) || !slices.Equal(strings.Fields(lines[0]), rows[0]) {
		return false
	}
	var starts []int
	header := []rune(lines[0])
	for i, c := range header {
		if c != ' ' && (i == 0 || header[i-1] == ' ') {
			starts = append(starts, i)
		}
	}
	if len(starts) != len(rows[0]) || len(starts) == 0 || starts[0] != 0 {
		return false
	}
	for i, line := range lines[1:] {
		if len(rows[i+1]) != len(starts) || !utf8.ValidString(line) {
			return false
		}
		chars := []rune(line)
		for j, start := range starts {
			end := len(chars)
			if j+1 < len(starts) {
				end = starts[j+1]
				if end > len(chars) || chars[end-1] != ' ' {
					return false
				}
			}
			if start >= end {
				return false
			}
			value := strings.TrimRight(string(chars[start:end]), " ")
			if value == "" || strings.ContainsAny(value, " \t") || value != strings.TrimRight(rows[i+1][j], " ") {
				return false
			}
		}
	}
	return true
}
