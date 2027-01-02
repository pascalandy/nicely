package client

import (
	"strings"
	"testing"
	"testing/fstest"
)

const (
	indexFrames = "  File \"/pkg/khal/khalendar/khalendar.py\", line 405, in _update_vevent\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 250, in update\n"
	expandFrames = indexFrames + "  File \"/pkg/khal/khalendar/backend.py\", line 375, in _update_impl\n" +
		"  File \"/pkg/khal/icalendar.py\", line 362, in expand\n" +
		"    dtstartend = [(start, start + duration) for start in dtstartl]\n"
	parseFrames = indexFrames + "  File \"/pkg/khal/icalendar.py\", line 550, in cal_from_ics\n" +
		"  File \"/pkg/icalendar/parser/content_line.py\", line 223, in raw_parts\n"
)

func TestTemporalTraceback(t *testing.T) {
	const intro = "Unknown exception happened.\nTraceback (most recent call last):\n"
	const reason = "unsupported operand type(s) for +: 'datetime.datetime' and 'datetime.time'"
	const failure = "TypeError: " + reason + "\n"
	const skip = "warning: Skipping local/other.ics: " + reason + "\nwarning: This event will not be available in khal."
	const extra = "TypeError: unrelated failure\n"
	const trace = intro + expandFrames + failure
	const input = trace + skip
	events := fstest.MapFS{
		"other.ics": {Data: []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:other\nDTSTART:20261225T100000Z\nDURATION:010000\nEND:VEVENT\nEND:VCALENDAR\n")},
		"good.ics":  {Data: []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:good\nDTSTART:20261225T100000Z\nDTEND:20261225T110000Z\nEND:VEVENT\nEND:VCALENDAR\n")},
	}
	for name, field := range map[string]string{
		"valid.ics": "DURATION:PT1H",
		"alarm.ics": "BEGIN:VALARM\nDURATION:010000\nEND:VALARM",
		"date.ics":  "DURATION:20261225",
	} {
		events[name] = &fstest.MapFile{Data: []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\n" + field + "\nEND:VEVENT\nEND:VCALENDAR\n")}
	}
	got, ok := parseSkipped(events, []byte(input))
	if !ok || len(got) != 1 || got[0] != "other.ics" {
		t.Errorf("expected a partial read, got %v, %t", got, ok)
	}
	for _, line := range strings.Split(input, "\n") {
		if strings.HasPrefix(line, "    ") {
			continue
		}
		if _, ok := parseSkipped(events, []byte(strings.Replace(input, line, "", 1))); ok {
			t.Errorf("accepted trace missing %q", line)
		}
	}
	for _, s := range []string{
		extra + input, intro + extra + expandFrames + failure + skip,
		trace + extra + skip, input + "\n" + extra, skip,
		intro + expandFrames + "    " + extra + failure + skip,
		strings.Replace(input, "other.ics", "absent.ics", 1),
		strings.Replace(input, "other.ics", "good.ics", 1),
		strings.Replace(input, "other.ics", "valid.ics", 1),
		strings.Replace(input, "other.ics", "alarm.ics", 1),
		strings.Replace(input, "other.ics", "date.ics", 1),
		strings.Replace(input, "in expand", "in unrelated", 1),
		strings.Replace(input, "khal/icalendar.py", "custom/icalendar.py", 1),
		strings.Replace(input, reason, "different failure", 1),
		strings.Replace(input, "TypeError:", "ERROR:", 1),
		strings.Replace(input, "TypeError:", "RuntimeError:", 1),
		strings.ReplaceAll(input, reason, "unrelated failure"),
		intro + expandFrames + extra + directCause + "\n" + traceStart + expandFrames + failure + skip,
	} {
		if _, ok := parseSkipped(events, []byte(s)); ok {
			t.Errorf("accepted unmatched traceback: %q", s)
		}
	}
}

const (
	traceIntro  = "Unknown exception happened.\n"
	traceStart  = "Traceback (most recent call last):\n"
	parserCause = traceStart + "  File \"/pkg/icalendar/parser/content_line.py\", line 209, in raw_parts\n"
	uidFrames   = indexFrames + "  File \"/pkg/khal/icalendar.py\", line 373, in assert_only_one_uid\n" +
		"  File \"/pkg/icalendar/caselessdict.py\", line 124, in __getitem__\n"
)

func TestDurationOperands(t *testing.T) {
	for _, tc := range []struct{ start, duration, left, right string }{
		{"20261225", "235959", "datetime.date", "datetime.time"},
		{"20261225T100000", "010000Z", "datetime.datetime", "datetime.time"},
		{"20261225T100000Z", "20261226", "datetime.datetime", "datetime.date"},
		{"20261225", "20261226T010000Z", "datetime.date", "datetime.datetime"},
		{"20261225", "20261226T010000Z/20261226T020000Z", "datetime.date", "tuple"},
	} {
		event := "BEGIN:VEVENT\nDURATION:" + tc.duration + "\nDTSTART:" + tc.start + "\nEND:VEVENT"
		message := "unsupported operand type(s) for +: '" + tc.left + "' and '" + tc.right + "'"
		if !durationAddition([]byte(event), "TypeError", message) {
			t.Errorf("expected %s for %q", message, event)
		}
		split := strings.Replace(event, "\nDTSTART:", "\nEND:VEVENT\nBEGIN:VEVENT\nDTSTART:", 1)
		if durationAddition([]byte(split), "TypeError", message) {
			t.Error("combined operands from separate events")
		}
	}
}

func traceFiles(names ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for _, name := range names {
		files[name] = &fstest.MapFile{Data: []byte("junk")}
	}
	return files
}
