package client

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

func count(s string) int {
	n := 0
	for line := range strings.SplitSeq(s, "\n") {
		if line != "" {
			n++
		}
	}
	return n
}

var (
	numbered = regexp.MustCompile(`^[0-9]+ .+$`)
	summary  = regexp.MustCompile(`^.+: [0-9]+ of [0-9]+ tasks shown$`)
)

func parse(action, text string, d lists) ([]string, bool) {
	rows := []string{}
	if !utf8.ValidString(text) || text != "" && !strings.HasSuffix(text, "\n") {
		return nil, false
	}
	parts := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	switch action {
	case "lsc", "lsprj":
		if text == "" {
			return rows, true
		}
		prefix := "@"
		if action == "lsprj" {
			prefix = "+"
		}
		for _, s := range parts {
			if !strings.HasPrefix(s, prefix) {
				return nil, false
			}
		}
		return parts, true
	case "files":
		for _, s := range parts[1:] {
			if _, ok := d[s]; !ok {
				return nil, false
			}
		}
		return parts[1:], len(parts) == len(d)+1
	}
	at := slices.Index(parts, "--")
	if at < 0 || at+1 >= len(parts) || !summary.MatchString(parts[at+1]) {
		return nil, false
	}
	for _, s := range parts[:at] {
		if !numbered.MatchString(s) {
			return nil, false
		}
	}
	return parts[:at], true
}

var (
	completed = regexp.MustCompile(`^x [0-9]{4}-[0-9]{2}-[0-9]{2} `)
	priority  = regexp.MustCompile(`^\([A-Z]\) `)
	report    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8} `)
)

func verified(action string, args []string, before, after lists) bool {
	want := maps.Clone(before)
	lines := strings.Split(before["todo.txt"], "\n")
	switch action {
	case "add", "addm":
		want["todo.txt"] += args[0] + "\n"
	case "addto":
		want[args[0]] += args[1] + "\n"
	case "archive", "report":
		want["todo.txt"] = ""
		for _, s := range lines {
			if strings.HasPrefix(s, "x ") {
				want["done.txt"] += s + "\n"
			} else if s != "" {
				want["todo.txt"] += s + "\n"
			}
		}
		if action == "report" {
			records := strings.Split(strings.TrimSuffix(after["report.txt"], "\n"), "\n")
			last := records[len(records)-1]
			if !report.MatchString(last) || report.ReplaceAllString(last, "") != strconv.Itoa(count(want["todo.txt"]))+" "+strconv.Itoa(count(want["done.txt"])) {
				return false
			}
			if after["report.txt"] != before["report.txt"] {
				want["report.txt"] += last + "\n"
			}
		}
	case "deduplicate":
		want["todo.txt"], _ = deduplicated(before["todo.txt"])
	default:
		n, _ := strconv.Atoi(args[0])
		i := n - 1
		changed := strings.Split(after["todo.txt"], "\n")
		if len(changed) != len(lines) {
			return false
		}
		old, newLine := lines[i], changed[i]
		plain := priority.ReplaceAllString(old, "")
		switch action {
		case "del", "move":
			if newLine != "" {
				return false
			}
			if action == "move" {
				want[args[1]] += old + "\n"
			}
		case "do":
			if !completed.MatchString(newLine) || completed.ReplaceAllString(newLine, "") != plain {
				return false
			}
		case "pri":
			if newLine != "("+args[1]+") "+plain {
				return false
			}
		case "depri":
			if newLine != plain {
				return false
			}
		case "remove":
			if strings.Join(strings.Fields(strings.ReplaceAll(old, args[1], "")), " ") != strings.Join(strings.Fields(newLine), " ") {
				return false
			}
		case "append":
			if newLine != old+" "+args[1] {
				return false
			}
		case "prepend":
			if newLine != priority.FindString(old)+args[1]+" "+plain {
				return false
			}
		case "replace":
			if newLine != priority.FindString(old)+args[1] {
				return false
			}
		}
		lines[i] = newLine
		want["todo.txt"] = strings.Join(lines, "\n")
	}
	return maps.Equal(want, after)
}

func deduplicated(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	seen := make(map[string]bool)
	changed := false
	for i, line := range lines {
		if line == "" {
			continue
		}
		if seen[line] {
			lines[i] = ""
			changed = true
		}
		seen[line] = true
	}
	return strings.Join(lines, "\n"), changed
}
