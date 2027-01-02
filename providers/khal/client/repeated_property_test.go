package client

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestRepeatedDateSkip(t *testing.T) {
	const reason = "'list' object has no attribute 'dt'"
	const trace = "Unknown exception happened.\nTraceback (most recent call last):\n" +
		"  File \"/pkg/khal/khalendar/khalendar.py\", line 405, in _update_vevent\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 247, in update\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 237, in <genexpr>\n" +
		"  File \"/pkg/khal/icalendar.py\", line 403, in sanitize\n" +
		"  File \"/pkg/khal/icalendar.py\", line 485, in invalid_timezone\n" +
		"    return prop.dt\nAttributeError: " + reason + "\n"
	const skip = "warning: Skipping local/other.ics: " + reason + "\nwarning: This event will not be available in khal."
	const extra = "AttributeError: unrelated failure\n"
	events := fstest.MapFS{"other.ics": {Data: []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nDTSTART:20261225T100000Z\nDTSTART:20261225T100000Z\nEND:VEVENT\nEND:VCALENDAR\n")}}
	got, ok := parseSkipped(events, []byte(trace+skip))
	if !ok || len(got) != 1 || got[0] != "other.ics" {
		t.Fatalf("expected only other.ics to be skipped, got %v, %t", got, ok)
	}
	for _, line := range strings.Split(trace+skip, "\n") {
		if strings.HasPrefix(line, "    ") {
			continue
		}
		if _, ok := parseSkipped(events, []byte(strings.Replace(trace+skip, line, "", 1))); ok {
			t.Errorf("accepted diagnostic without %q", line)
		}
	}
	for _, input := range []string{
		trace + strings.Replace(skip, "other.ics", "missing.ics", 1),
		skip, extra + trace + skip, trace + extra + skip, trace + skip + "\n" + extra,
		strings.Replace(trace, "invalid_timezone", "unrelated", 1) + skip,
		strings.Replace(trace, "AttributeError", "RuntimeError", 1) + skip,
		trace + strings.Replace(skip, reason, "another reason", 1),
		strings.ReplaceAll(trace+skip, reason, "unrelated failure"),
	} {
		if _, ok := parseSkipped(events, []byte(input)); ok {
			t.Errorf("accepted unrelated diagnostic: %q", input)
		}
	}
}

func TestRepeatedPropertyScope(t *testing.T) {
	const date = "DTSTART:20261225T100000Z\n"
	for _, tc := range []struct {
		event string
		want  bool
	}{
		{date + "dtstart;VALUE=DATE:20261225\n", true},
		{date + "DTSTA\n RT:20261225T110000Z\n", true},
		{date + "DTEND:20261225T110000Z\n", false},
		{date + "END:VEVENT\nBEGIN:VEVENT\n" + date, false},
		{date + "BEGIN:VALARM\n" + date + "END:VALARM\n", false},
	} {
		data := []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\n" + tc.event + "END:VEVENT\nEND:VCALENDAR\n")
		if repeatedInEvent(data, []string{"DTSTART", "DTEND"}) != tc.want {
			t.Errorf("unexpected duplicate detection for %q", tc.event)
		}
	}
}

func TestRepeatedDurationWithParseReport(t *testing.T) {
	const header = "error: Errors occurred when parsing local/other.ics for the following reasons:\n"
	const detail = "error: ('DURATION', \"Expected datetime, date, or time. Got: 'NOTADURATION'\")\n"
	const footer = "error: This might lead to this event being shown wrongly or not at all.\n"
	const report = header + detail + footer
	const reason = "'list' object has no attribute 'dt'"
	const trace = "Unknown exception happened.\nTraceback (most recent call last):\n" +
		"  File \"/pkg/khal/khalendar/khalendar.py\", line 405, in _update_vevent\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 250, in update\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 375, in _update_impl\n" +
		"  File \"/pkg/khal/icalendar.py\", line 239, in expand\n" +
		"    duration = vevent[\"DURATION\"].dt\nAttributeError: " + reason + "\n"
	const skip = "warning: Skipping local/other.ics: " + reason + "\nwarning: This event will not be available in khal."
	const valid = "DURATION:PT1H\n"
	const invalid = "DURATION:NOTADURATION\n"
	const extra = "ValueError: unrelated failure\n"
	for _, values := range []string{valid + invalid, invalid + valid, invalid + invalid} {
		data := []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:other\n" + values + "END:VEVENT\nEND:VCALENDAR\n")
		events := fstest.MapFS{"other.ics": {Data: data}}
		prefix := report
		if values == invalid+invalid {
			prefix = header + detail + detail + footer
		}
		got, ok := parseSkipped(events, []byte(prefix+trace+skip))
		if !ok || len(got) != 1 || got[0] != "other.ics" {
			t.Errorf("durations %q: got %v, %t", values, got, ok)
		}
		for _, input := range []string{
			header + footer + trace + skip,
			header + detail + trace + skip,
			detail + footer + trace + skip,
			strings.Replace(prefix, "other.ics", "another.ics", 1) + trace + skip,
			prefix + skip,
			prefix + extra + trace + skip,
			prefix + trace + extra + skip,
			prefix + trace + strings.Replace(skip, reason, "unrelated", 1),
			prefix + strings.Replace(trace, "expand", "other", 1) + skip,
			prefix + trace + skip + "\n" + extra,
		} {
			if _, ok := parseSkipped(events, []byte(input)); ok {
				t.Errorf("accepted incomplete or unrelated diagnostic: %q", input)
			}
		}
	}
}
