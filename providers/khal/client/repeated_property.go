package client

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
)

// Khal 0.14.1 turns repeated properties into lists. Match the operation
// that failed, the complete traceback and the property in Khal's copy.
var repeatedPropertyTraces = []struct {
	fields    []string
	calls     []string
	exception string
}{
	{[]string{"UID"}, []string{"icalendar.assert_only_one_uid"}, "TypeError: unhashable type: 'list'"},
	{[]string{"DTSTART", "DTEND", "DUE", "RECURRENCE-ID"}, []string{"backend.<genexpr>", "icalendar.sanitize", "icalendar.invalid_timezone"}, "AttributeError: 'list' object has no attribute 'dt'"},
	{[]string{"DURATION"}, []string{"backend._update_impl", "icalendar.expand"}, "AttributeError: 'list' object has no attribute 'dt'"},
	{[]string{"RRULE"}, []string{"backend._update_impl", "icalendar.expand"}, "AttributeError: 'list' object has no attribute 'to_ical'"},
}

var khalFrame = regexp.MustCompile(`^  File "(?:.*/)?khal/(?:khalendar/)?(khalendar|backend|icalendar)\.py", line [0-9]+, in (\S+)$`)

func repeatedPropertyTrace(events fs.FS, file string, lines []string, reason string, notice bool) (matched, valid bool) {
	for _, rule := range repeatedPropertyTraces {
		_, message, _ := strings.Cut(rule.exception, ": ")
		if message != reason {
			continue
		}
		matched = true
		if !notice || events == nil || !matchesFrames(lines, rule.calls, rule.exception) {
			continue
		}
		data, err := fs.ReadFile(events, file)
		return true, err == nil && repeatedInEvent(data, rule.fields)
	}
	return matched, false
}

func matchesFrames(lines, calls []string, exception string) bool {
	if len(lines) < 2 || lines[0] != unknownException || lines[1] != tracebackHeader {
		return false
	}
	lines = lines[2:]
	for _, call := range append([]string{"khalendar._update_vevent", "backend.update"}, calls...) {
		if len(lines) == 0 {
			return false
		}
		frame := khalFrame.FindStringSubmatch(lines[0])
		if frame == nil || frame[1]+"."+frame[2] != call {
			return false
		}
		lines = lines[1:]
		for len(lines) > 0 && strings.HasPrefix(lines[0], "    ") {
			lines = lines[1:]
		}
	}
	return len(lines) == 1 && lines[0] == exception
}

func repeatedInEvent(data []byte, fields []string) bool {
	seen := make(map[string]bool)
	depth := 0
	for _, line := range properties(data) {
		name, value := property(line)
		switch name {
		case "BEGIN":
			if depth > 0 || strings.EqualFold(value, "VEVENT") {
				depth++
			}
		case "END":
			if depth > 0 {
				depth--
				if depth == 0 {
					clear(seen)
				}
			}
		default:
			if depth == 1 && slices.Contains(fields, name) {
				if seen[name] {
					return true
				}
				seen[name] = true
			}
		}
	}
	return false
}
