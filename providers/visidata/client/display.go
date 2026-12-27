package client

import (
	"encoding/xml"
	"slices"
	"strings"
)

// Decode the lines VisiData reloaded from a presentation file, which
// has no local table loader. The complete byte check runs separately.
func displayMatches(format string, lines []string, want [][]string) bool {
	if format == "html" {
		var table struct {
			Rows []struct {
				Header []string `xml:"th"`
				Cells  []string `xml:"td"`
			} `xml:"tr"`
		}
		_, body, ok := strings.Cut(strings.Join(lines, "\n"), "</h2>")
		if !ok || xml.Unmarshal([]byte(body), &table) != nil || len(table.Rows) != len(want) {
			return false
		}
		for i, row := range table.Rows {
			if i == 0 {
				if !slices.Equal(row.Header, want[i]) || len(row.Cells) != 0 {
					return false
				}
			} else if !slices.Equal(row.Cells, want[i]) || len(row.Header) != 0 {
				return false
			}
		}
		return true
	}
	if len(lines) == 0 || lines[len(lines)-1] != "" {
		return false
	}
	lines = lines[:len(lines)-1]
	if format == "md" {
		if len(lines) < 2 {
			return false
		}
		lines = append([]string{lines[0]}, lines[2:]...)
	}
	if len(lines) != len(want) {
		return false
	}
	for i, line := range lines {
		sep := "|"
		if format == "jira" && i == 0 {
			sep = "||"
		}
		if !strings.HasPrefix(line, sep) || !strings.HasSuffix(line, sep) {
			return false
		}
		cells := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, sep), sep), sep)
		if len(cells) != len(want[i]) {
			return false
		}
		for j, s := range cells {
			s = strings.TrimRight(s, " ")
			if format == "md" {
				var text strings.Builder
				escaped := false
				for _, ch := range s {
					if ch == '\\' && !escaped {
						escaped = true
						continue
					}
					text.WriteRune(ch)
					escaped = false
				}
				if escaped {
					return false
				}
				s = text.String()
			}
			if s != want[i][j] {
				return false
			}
		}
	}
	return true
}
