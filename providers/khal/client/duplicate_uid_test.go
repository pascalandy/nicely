package client

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDuplicateUIDSkip(t *testing.T) {
	const reason = "unhashable type: 'list'"
	const trace = "Unknown exception happened.\nTraceback (most recent call last):\n" +
		"  File \"/pkg/khal/khalendar/khalendar.py\", line 405, in _update_vevent\n" +
		"  File \"/pkg/khal/khalendar/backend.py\", line 227, in update\n" +
		"  File \"/pkg/khal/icalendar.py\", line 373, in assert_only_one_uid\n" +
		"    uids.add(item[\"UID\"])\nTypeError: " + reason + "\n"
	const skip = "warning: Skipping local/other.ics: " + reason + "\nwarning: This event will not be available in khal."
	const extra = "TypeError: unrelated failure\n"
	events := fstest.MapFS{"other.ics": {Data: []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:other\nUID:other\nEND:VEVENT\nEND:VCALENDAR\n")}}
	got, ok := parseSkipped(events, []byte(trace+skip))
	if !ok || len(got) != 1 || got[0] != "other.ics" {
		t.Fatalf("expected one skipped file, got %v, %t", got, ok)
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
		skip,
		extra + trace + skip,
		strings.Replace(trace, "  File ", extra+"  File ", 1) + skip,
		trace + extra + skip,
		trace + skip + "\n" + extra,
		strings.Replace(trace, "assert_only_one_uid", "other_check", 1) + skip,
		trace + strings.Replace(skip, reason, "other reason", 1),
		strings.ReplaceAll(trace+skip, reason, "unrelated failure"),
	} {
		if _, ok := parseSkipped(events, []byte(input)); ok {
			t.Errorf("accepted unrelated diagnostic: %q", input)
		}
	}
}
