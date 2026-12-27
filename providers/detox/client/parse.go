package client

import "strings"

func parse(r *Result, path, text string, original string) bool {
	body, ok := strings.CutSuffix(text, "\n")
	if path == "detox inspect" && text == "" {
		r.Lines = []string{}
		return true
	}
	if path == "detox clean" {
		if ok != strings.HasSuffix(original, "\n") {
			return false
		}
	} else if !ok {
		return false
	}
	lines := strings.Split(body, "\n")
	if path == "detox clean" {
		names := strings.Split(strings.TrimSuffix(original, "\n"), "\n")
		if len(lines) != len(names) {
			return false
		}
		for i, line := range lines {
			if !valid(line) {
				return false
			}
			if line != names[i] {
				r.Changed++
			}
		}
		r.Lines, r.Count = lines, len(lines)
		return true
	}
	if path == "detox list" {
		if lines[0] != "available sequences:" {
			return false
		}
		lines = lines[1:]
	}
	ignore, source, filter := false, false, false
	r.Lines = []string{}
	for _, line := range lines {
		if line == "" {
			continue
		}
		if !valid(line) {
			return false
		}
		switch {
		case line == "files to ignore:":
			ignore = true
		case ignore:
			if !strings.HasPrefix(line, "\t") {
				return false
			}
		case path == "detox list":
			name, ok := strings.CutPrefix(line, "\t")
			if !ok || name == "" {
				return false
			}
			r.Lines = append(r.Lines, strings.TrimSuffix(name, " (*)"))
			r.Count++
		default:
			switch {
			case strings.HasPrefix(line, "sequence name: ") && len(line) > len("sequence name: "):
				if r.Count > 0 && (!source || !filter) {
					return false
				}
				r.Count++
				source, filter = false, false
			case strings.HasPrefix(line, "\tsource file: ") && r.Count > 0:
				source = true
			case strings.HasPrefix(line, "\tcleaner: ") && source:
				filter = true
			case strings.HasPrefix(line, "\t\t") && filter && strings.Contains(line, ": "):
			default:
				return false
			}
			r.Lines = append(r.Lines, line)
		}
	}
	return path == "detox list" || source && filter || r.Count == 0 && ignore
}
