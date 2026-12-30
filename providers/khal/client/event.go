package client

import (
	"bytes"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pascalandy/nicely/sdk/platform"
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,149}$`)

func newEvent(args []string) []byte {
	start, e := time.Parse(layout, args[2])
	end, f := time.Parse(layout, args[3])
	if e != nil || f != nil || !end.After(start) || !safeID.MatchString(args[1]) || strings.ContainsAny(args[4], "\r\n\x00") || strings.TrimSpace(args[4]) == "" {
		return nil
	}
	title := strings.NewReplacer("\\", "\\\\", ",", "\\,", ";", "\\;").Replace(args[4])
	const stamp = "20060102T150405Z"
	return []byte(strings.Join([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Nicely//Khal//EN", "BEGIN:VEVENT", "UID:" + args[1], "DTSTAMP:" + time.Now().UTC().Format(stamp), "DTSTART:" + start.Format(stamp), "DTEND:" + end.Format(stamp), "SUMMARY:" + title, "END:VEVENT", "END:VCALENDAR", ""}, "\r\n"))
}

// Unfold before looking up properties. Parameters belong to the property
// name, not the UID. A nested VALARM can have a UID of its own.
func properties(data []byte) []string {
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	return strings.Split(strings.TrimSpace(text), "\n")
}

func property(line string) (string, string) {
	quoted := false
	for i, c := range line {
		if c == '"' {
			quoted = !quoted
		}
		if c == ':' && !quoted {
			name, _, _ := strings.Cut(line[:i], ";")
			return strings.ToUpper(name), line[i+1:]
		}
	}
	return "", ""
}

// Count components per UID, including each recurrence exception. Khal
// handles the date, recurrence and time zone semantics in private storage.
func components(data []byte) map[string]int {
	lines := properties(data)
	if !strings.EqualFold(lines[0], "BEGIN:VCALENDAR") || !strings.EqualFold(lines[len(lines)-1], "END:VCALENDAR") {
		return nil
	}
	var stack []string
	var uid string
	counts := map[string]int{}
	for i, line := range lines {
		if line == "" {
			continue
		}
		name, value := property(line)
		if name == "" {
			return nil
		}
		switch name {
		case "BEGIN":
			component := strings.ToUpper(value)
			if i > 0 && component == "VCALENDAR" {
				return nil
			}
			stack = append(stack, component)
		case "END":
			if len(stack) == 0 || !strings.EqualFold(stack[len(stack)-1], value) {
				return nil
			}
			if stack[len(stack)-1] == "VEVENT" {
				if strings.TrimSpace(uid) == "" {
					return nil
				}
				counts[uid]++
				uid = ""
			}
			stack = stack[:len(stack)-1]
		case "UID":
			if len(stack) == 2 && stack[1] == "VEVENT" {
				if uid != "" {
					return nil
				}
				uid = value
			}
		case "RRULE", "EXRULE":
			if !validRule(value) {
				return nil
			}
		}
	}
	if len(stack) != 0 {
		return nil
	}
	return counts
}

// validRule rejects non-positive or non-integer INTERVAL and COUNT parts before
// Khal expands recurrences, because INTERVAL=0 makes Khal 0.14.1 hang forever.
func validRule(value string) bool {
	seen := false
	for part := range strings.SplitSeq(value, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			return false
		}
		seen = true
		switch strings.ToUpper(strings.TrimSpace(key)) {
		case "INTERVAL", "COUNT":
			n, err := strconv.Atoi(strings.TrimSpace(val))
			if err != nil || n <= 0 {
				return false
			}
		}
	}
	return seen
}

func readCalendar(path string) ([]byte, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	return bytes.TrimPrefix(data, []byte("\ufeff")), err
}

// Khal 0.14.1 can report a normal input diagnostic or propagate the
// calendar decoder's exception. printics alone does not expand RRULE.
// See sources/calendar-runs.txt and intake.toml. Unrelated failures stay RUNTIME.
func inputFailure(stderr []byte) bool {
	text := strings.TrimSpace(string(stderr))
	if strings.Contains(text, "error occurred when trying to import") || strings.Contains(text, "Error when trying to import") ||
		strings.Contains(text, "Unsupported recurrence.") || strings.Contains(text, "Recurrence defined but will never occur.") {
		return true
	}
	last := text[strings.LastIndexByte(text, '\n')+1:]
	if strings.HasPrefix(last, "icalendar.error.") {
		return true
	}
	if !strings.Contains(text, "/icalendar/") && !strings.Contains(text, "/dateutil/rrule.py") && !strings.Contains(text, "/khal/icalendar.py") && !strings.Contains(text, "/khal/khalendar/event.py") {
		return false
	}
	kind, _, _ := strings.Cut(last, ":")
	switch kind {
	case "ValueError", "KeyError", "TypeError", "OverflowError", "IndexError", "AttributeError", "UnicodeDecodeError":
		return true
	}
	return false
}

// parseSkipped reads Khal's exit-0 stderr for documented skipped-file warnings
// and their preceding Python tracebacks. Any other stderr fails with RUNTIME.
// See sources/calendar-runs.txt and intake.toml.
func parseSkipped(stderr []byte) ([]string, bool) {
	trimmed := strings.TrimSpace(string(stderr))
	if trimmed == "" {
		return []string{}, true
	}
	lines := strings.Split(strings.ReplaceAll(trimmed, "\r\n", "\n"), "\n")
	var skipped, pending []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			continue
		}
		if file, ok := strings.CutPrefix(line, "warning: Skipping local/"); ok {
			name, _, ok := strings.Cut(file, ".ics:")
			if !ok || name == "" || strings.Contains(name, "/") || !validTraceback(pending) {
				return nil, false
			}
			pending = nil
			skipped = append(skipped, name+".ics")
			continue
		}
		if line == "warning: This event will not be available in khal." {
			if len(pending) > 0 || len(skipped) == 0 {
				return nil, false
			}
			continue
		}
		if file, ok := strings.CutPrefix(line, "warning: "); ok {
			if name, _, ok := strings.Cut(file, ".ics:"); ok && name != "" && !strings.ContainsAny(name, "/ \t") &&
				i+1 < len(lines) && lines[i+1] == "warning: This event will not be available in khal." {
				if !validTraceback(pending) {
					return nil, false
				}
				pending = nil
				skipped = append(skipped, name+".ics")
				i++
				continue
			}
		}
		pending = append(pending, line)
	}
	if len(pending) > 0 || len(skipped) == 0 {
		return nil, false
	}
	return skipped, true
}

func validTraceback(lines []string) bool {
	for _, line := range lines {
		switch line {
		case "Unknown exception happened.",
			"Traceback (most recent call last):",
			"The above exception was the direct cause of the following exception:",
			"During handling of the above exception, another exception occurred:":
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		kind, _, _ := strings.Cut(line, ":")
		if !isPythonException(kind) {
			return false
		}
	}
	return true
}

func isPythonException(name string) bool {
	if name == "" || strings.ContainsAny(name, " \t") {
		return false
	}
	parts := strings.Split(name, ".")
	last := parts[len(parts)-1]
	if last == "" || !unicode.IsUpper(rune(last[0])) {
		return false
	}
	for _, r := range name {
		if r != '.' && r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}
