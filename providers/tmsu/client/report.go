package client

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Report holds one item per match, status entry or duplicate group.
type Report struct {
	Items []string
	Bytes int64
}

func decode(action, raw string) (Report, bool) {
	var r Report
	if !utf8.ValidString(raw) {
		return r, false
	}
	if action == "files" {
		if raw == "" {
			return Report{Items: []string{}}, true
		}
		if !strings.HasSuffix(raw, "\x00") {
			return r, false
		}
		r.Items = strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
		for _, v := range r.Items {
			if v == "" {
				return Report{}, false
			}
		}
		return r, true
	}
	if strings.ContainsRune(raw, 0) || raw != "" && !strings.HasSuffix(raw, "\n") {
		return r, false
	}
	lines := []string{}
	if raw != "" {
		lines = strings.Split(strings.TrimSuffix(raw, "\n"), "\n")
	}
	switch action {
	case "info":
		if len(lines) != 3 || !strings.HasPrefix(lines[0], "Database: ") || !strings.HasPrefix(lines[1], "Root path: ") || !strings.HasPrefix(lines[2], "Size: ") {
			return r, false
		}
		n, err := strconv.ParseInt(strings.TrimPrefix(lines[2], "Size: "), 10, 64)
		return Report{Bytes: n}, err == nil && n > 0
	case "dupes":
		return groups(lines)
	case "tags", "values", "untagged", "status":
		for _, line := range lines {
			if line == "" || action == "status" && (len(line) < 3 || line[1] != ' ' || !strings.ContainsAny(line[:1], "TM!U")) {
				return r, false
			}
		}
		return Report{Items: lines}, true
	case "repair":
		return Report{Items: lines}, true
	default:
		return r, raw == ""
	}
}

func groups(lines []string) (Report, bool) {
	r := Report{Items: []string{}}
	for len(lines) > 0 {
		if lines[0] == "" {
			lines = lines[1:]
			continue
		}
		var n int
		if _, err := fmt.Sscanf(lines[0], "Set of %d duplicates:", &n); err != nil || n < 2 || n >= len(lines) || lines[0] != fmt.Sprintf("Set of %d duplicates:", n) {
			return Report{}, false
		}
		paths := make([]string, n)
		for i, line := range lines[1 : n+1] {
			if !strings.HasPrefix(line, "  ") || len(line) == 2 {
				return Report{}, false
			}
			paths[i] = line[2:]
		}
		r.Items = append(r.Items, strings.Join(paths, "\n"))
		lines = lines[n+1:]
	}
	return r, true
}
