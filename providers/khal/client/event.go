package client

import (
	"bytes"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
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
	counts, valid := scanCalendar(data, false)
	if !valid {
		return nil
	}
	return counts
}

// An existing event reserves its UID even when its recurrence is unsafe
// to expand or the calendar contains other objects we cannot replace.
func scanCalendar(data []byte, replacing bool) (map[string]int, bool) {
	valid := true
	lines := properties(data)
	if !strings.EqualFold(lines[0], "BEGIN:VCALENDAR") || !strings.EqualFold(lines[len(lines)-1], "END:VCALENDAR") {
		return nil, false
	}
	var stack []string
	var uidProperties int
	counts := map[string]int{}
	for i, line := range lines {
		if line == "" {
			continue
		}
		name, value := property(line)
		if name == "" {
			return nil, false
		}
		switch name {
		case "BEGIN":
			component := strings.ToUpper(value)
			if i > 0 && component == "VCALENDAR" || component == "VEVENT" && len(stack) != 1 {
				return nil, false
			}
			if replacing && len(stack) == 1 && component != "VEVENT" && component != "VTIMEZONE" {
				valid = false
			}
			stack = append(stack, component)
		case "END":
			if len(stack) == 0 || !strings.EqualFold(stack[len(stack)-1], value) {
				return nil, false
			}
			if stack[len(stack)-1] == "VEVENT" {
				if uidProperties != 1 {
					valid = false
				}
				uidProperties = 0
			}
			stack = stack[:len(stack)-1]
		case "UID":
			if len(stack) == 2 && stack[1] == "VEVENT" {
				uidProperties++
				if strings.TrimSpace(value) == "" {
					valid = false
				} else {
					counts[value]++
				}
			}
		case "RRULE", "EXRULE":
			if !validRule(value) {
				valid = false
			}
		}
	}
	if len(stack) != 0 {
		return nil, false
	}
	return counts, valid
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

// Khal 0.14.1 can report a normal import diagnostic or propagate an
// icalendar.error or ValueError from icalendar or dateutil/rrule.py.
// See sources/calendar-runs.txt and intake.toml. Unrelated failures stay RUNTIME.
func inputFailure(stderr []byte) bool {
	text := strings.TrimSpace(string(stderr))
	if strings.Contains(text, "error occurred when trying to import") || strings.Contains(text, "Error when trying to import") {
		return true
	}
	last := text[strings.LastIndexByte(text, '\n')+1:]
	if strings.HasPrefix(last, "icalendar.error.") {
		return true
	}
	if !strings.Contains(text, "icalendar/") && !strings.Contains(text, "dateutil/rrule.py") {
		return false
	}
	kind, _, _ := strings.Cut(last, ":")
	return kind == "ValueError"
}

const (
	unavailable      = "warning: This event will not be available in khal."
	unknownException = "Unknown exception happened."
	tracebackHeader  = "Traceback (most recent call last):"
	directCause      = "The above exception was the direct cause of the following exception:"
	duringHandling   = "During handling of the above exception, another exception occurred:"
)

// parseSkipped reads Khal's exit-0 stderr for documented skipped-file warnings
// and their preceding Python tracebacks. Any other stderr fails with RUNTIME.
// See sources/calendar-runs.txt and intake.toml.
func parseSkipped(events fs.FS, stderr []byte) ([]string, bool) {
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
			name, reason, ok := strings.Cut(file, ".ics:")
			notice := i+1 < len(lines) && lines[i+1] == unavailable
			if !ok || name == "" || strings.Contains(name, "/") || !validSkip(events, pending, name+".ics", strings.TrimSpace(reason), notice) {
				return nil, false
			}
			pending = nil
			skipped = append(skipped, name+".ics")
			if notice {
				i++
			}
			continue
		}
		if file, ok := strings.CutPrefix(line, "warning: "); ok {
			name, reason, found := strings.Cut(file, ".ics: ")
			recurrence := reason == "Unsupported recurrence. UNTIL is before DTSTART." ||
				reason == "Recurrence defined but will never occur."
			if found && recurrence && name != "" && !strings.ContainsAny(name, "/\t") && len(pending) == 0 &&
				i+1 < len(lines) && lines[i+1] == unavailable {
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

// Khal logs each parser error as a Python (property, message) tuple.
var parseDetail = regexp.MustCompile(`^error: \((None|'[A-Za-z0-9-]+'), ('([^'\\]|\\.)*'|"([^"\\]|\\.)*")\)$`)

func validSkip(events fs.FS, lines []string, file, reason string, notice bool) bool {
	if reason == "" {
		// Khal 0.14.1 reports multiple UIDs before a skip with no reason.
		return notice && slices.Equal(lines, []string{
			"warning: The .ics file at local/" + file + " contains multiple UIDs.",
			"warning: This should not occur in vdir .ics files.",
			"warning: If you didn't edit the file by hand, please report a bug at https://github.com/pimutils/khal/issues .",
			"warning: If you want to import it, please use `khal import FILE`.",
		})
	}
	trace, ok := afterParseReport(lines, file, notice)
	if !ok {
		return false
	}
	if matched, valid := repeatedPropertyTrace(events, file, trace, reason, notice); matched {
		return valid
	}
	return len(trace) == 0 || validTraceback(trace, reason)
}

// A parse report can precede either kind of traceback for the same file.
func afterParseReport(lines []string, file string, notice bool) ([]string, bool) {
	const header = "error: Errors occurred when parsing local/"
	const footer = "error: This might lead to this event being shown wrongly or not at all."
	if len(lines) == 0 || !strings.HasPrefix(lines[0], header) {
		return lines, true
	}
	if !notice || lines[0] != header+file+" for the following reasons:" {
		return nil, false
	}
	i := 1
	for i < len(lines) && parseDetail.MatchString(lines[i]) {
		i++
	}
	if i == 1 || i == len(lines) || lines[i] != footer {
		return nil, false
	}
	lines = lines[i+1:]
	return lines, len(lines) == 0 || lines[0] == unknownException
}

// Every exception needs its own stack. Only the final exception explains
// the skip. Earlier exceptions must be linked to the next traceback.
func validTraceback(lines []string, reason string) bool {
	if len(lines) > 0 && lines[0] == unknownException {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[0] == tracebackHeader {
		lines = lines[1:]
		if len(lines) == 0 || !strings.HasPrefix(lines[0], "  File ") {
			return false
		}
		for len(lines) > 0 && (strings.HasPrefix(lines[0], "  File ") || strings.HasPrefix(lines[0], "    ")) {
			lines = lines[1:]
		}
		if len(lines) == 0 {
			return false
		}
		kind, message, ok := strings.Cut(lines[0], ": ")
		if !ok || message == "" {
			return false
		}
		if kind != "KeyError" && kind != "ValueError" && !strings.HasPrefix(kind, "icalendar.error.") {
			return false
		}
		if len(lines) == 1 {
			return message == reason && (kind != "KeyError" || message == "'UID'")
		}
		if lines[1] != directCause && lines[1] != duringHandling {
			return false
		}
		lines = lines[2:]
	}
	return false
}
