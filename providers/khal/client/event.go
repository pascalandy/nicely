package client

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"time"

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
		}
	}
	if len(stack) != 0 {
		return nil
	}
	return counts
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
// See sources/calendar-runs.txt. An unrelated program failure stays RUNTIME.
func inputFailure(stderr []byte) bool {
	text := strings.TrimSpace(string(stderr))
	if strings.Contains(text, "error occurred when trying to import") || strings.Contains(text, "Error when trying to import") {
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
