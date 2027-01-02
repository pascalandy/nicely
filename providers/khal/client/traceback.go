package client

import (
	"io/fs"
	"regexp"
	"strings"
	"time"
)

var (
	indexFrame    = regexp.MustCompile(`^  File "(?:.*/)?(khal|icalendar|dateutil)/([^"]+)\.py", line [1-9][0-9]*, in (\S+)$`)
	exceptionName = regexp.MustCompile(`^(?:[A-Z][[:word:]]*(?:Error|Exception)|icalendar\.error\.[A-Z][[:word:]]*)$`)
)

// Only the final traceback starts at Khal's event indexer. Earlier traces
// must belong to a library called by that stack and be explicitly linked.
func validIndexSkip(events fs.FS, file string, lines []string, reason string) bool {
	if events == nil {
		return false
	}
	data, err := fs.ReadFile(events, file)
	if err != nil {
		return false
	}
	if len(lines) == 0 {
		// Khal reports unsupported recurrence ranges without a traceback.
		return reason == "The parameter `THISANDPRIOR` is not (and will not be) supported by khal "+
			"(as applications supporting the latest standard MUST NOT create those. "+
			"Therefore event "+file+" from calendar local will not be shown in khal"
	}
	if lines[0] != unknownException {
		return false
	}
	lines = lines[1:]
	var cause string
	for len(lines) > 0 && lines[0] == tracebackHeader {
		stack, rest := indexStack(lines[1:])
		if len(stack) == 0 || len(rest) == 0 {
			return false
		}
		kind, message, ok := strings.Cut(rest[0], ": ")
		if !ok || message == "" || !exceptionName.MatchString(kind) {
			return false
		}
		if len(rest) == 1 {
			return message == reason && indexOrigin(stack, cause, data, kind, message)
		}
		if rest[1] != directCause && rest[1] != duringHandling {
			return false
		}
		for _, frame := range stack {
			lib, _, _ := strings.Cut(frame, "/")
			if lib == "khal" || cause != "" && cause != lib {
				return false
			}
			cause = lib
		}
		lines = rest[2:]
	}
	return false
}

func indexStack(lines []string) ([]string, []string) {
	var stack []string
	for len(lines) > 0 {
		m := indexFrame.FindStringSubmatch(lines[0])
		if m == nil {
			break
		}
		stack = append(stack, m[1]+"/"+m[2]+"."+m[3])
		lines = lines[1:]
		for len(lines) > 0 && strings.HasPrefix(lines[0], "    ") {
			label, _, found := strings.Cut(strings.TrimSpace(lines[0]), ": ")
			if found && (exceptionName.MatchString(label) || label == "error" || label == "ERROR") {
				return nil, nil
			}
			lines = lines[1:]
		}
	}
	return stack, lines
}

func indexOrigin(stack []string, cause string, data []byte, kind, message string) bool {
	if len(stack) < 3 || stack[0] != "khal/khalendar/khalendar._update_vevent" || stack[1] != "khal/khalendar/backend.update" {
		return false
	}
	stack = stack[2:]
	if kind == "KeyError" && (stack[0] != "khal/icalendar.assert_only_one_uid" || message != "'UID'") {
		return false
	}
	switch stack[0] {
	case "khal/khalendar/backend._update_impl":
		if len(stack) < 2 || stack[1] != "khal/icalendar.expand" {
			return false
		}
		if len(stack) == 2 {
			return cause == "" && durationAddition(data, kind, message)
		}
		stack = stack[2:]
	case "khal/khalendar/backend.<genexpr>":
		if len(stack) < 2 || stack[1] != "khal/icalendar.sanitize" {
			return false
		}
		stack = stack[2:]
		if len(stack) == 1 && stack[0] == "khal/icalendar.invalid_timezone" {
			// A repeated date must pass the property and exception checks.
			return false
		}
		if len(stack) > 0 && (stack[0] == "khal/icalendar.invalid_timezone" || stack[0] == "khal/icalendar.sanitize_timerange") {
			stack = stack[1:]
		}
	case "khal/icalendar.cal_from_ics", "khal/icalendar.assert_only_one_uid":
		if len(stack) < 2 || !strings.HasPrefix(stack[1], "icalendar/") {
			return false
		}
		stack = stack[1:]
	default:
		return false
	}
	for _, frame := range stack {
		if strings.HasPrefix(frame, "khal/") {
			return false
		}
		if strings.HasPrefix(frame, cause+"/") {
			cause = ""
		}
	}
	return cause == ""
}

// The calendar decoder can read an absolute date or time where an
// interval was expected. Check the reported operand against the event,
// not an alarm or a different file that happened to have a duration.
func durationAddition(data []byte, kind, message string) bool {
	if kind != "TypeError" {
		return false
	}
	var start, duration string
	depth := 0
	for _, line := range properties(data) {
		name, value := property(line)
		switch name {
		case "BEGIN":
			if depth > 0 || strings.EqualFold(value, "VEVENT") {
				depth++
			}
		case "END":
			if depth == 1 && strings.EqualFold(value, "VEVENT") {
				if start != "" && duration != "" && message == "unsupported operand type(s) for +: '"+start+"' and '"+duration+"'" {
					return true
				}
				start, duration = "", ""
			}
			if depth > 0 {
				depth--
			}
		case "DTSTART":
			if depth == 1 {
				start = temporalOperand(value)
			}
		case "DURATION":
			if depth == 1 {
				duration = temporalOperand(value)
			}
		}
	}
	return false
}

func temporalOperand(value string) string {
	if strings.Contains(value, "/") {
		return "tuple"
	}
	for _, form := range []struct{ layout, operand string }{
		{"150405", "datetime.time"}, {"20060102", "datetime.date"}, {"20060102T150405", "datetime.datetime"},
	} {
		if _, err := time.Parse(form.layout, strings.TrimSuffix(value, "Z")); err == nil {
			return form.operand
		}
	}
	return ""
}
