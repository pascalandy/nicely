package client

import (
	"bytes"
	"strings"
	"testing"
)

func TestDays(t *testing.T) {
	var r Result
	if !r.decode("list", []byte(`[]
[{"uid":"a","title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`)) || r.Count != 1 || r.Events[0].Title != "Trip" {
		t.Fatal(r)
	}
	if !r.decode("list", []byte(`[{"uid":"a","title":"","start":"2026-12-24","end":"2026-12-26"}]`)) || r.Count != 1 || r.Events[0].Title != "" {
		t.Fatalf("explicit empty title should be preserved: %+v", r)
	}
	for _, bad := range []string{
		"null",
		"[{}]",
		"[null]",
		"[] [",
		"",
		`[{"uid":"a","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":"a","title":null,"start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":null,"title":"Trip","start":"2026-12-24","end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","start":null,"end":"2026-12-26"}]`,
		`[{"uid":"a","title":"Trip","start":"2026-12-24"}]`,
		`[{"uid":"a","title":"Trip","start":"2026-12-24","end":null}]`,
	} {
		if r.decode("list", []byte(bad)) {
			t.Fatalf("expected decode to reject %s", bad)
		}
	}
}

func TestCalendarParseDiagnostics(t *testing.T) {
	const header = "error: Errors occurred when parsing local/bad file.ics for the following reasons:\n"
	const detail = "error: ('DURATION', \"Invalid 'duration'\")\n"
	const footer = "error: This might lead to this event being shown wrongly or not at all.\n"
	const trace = "Unknown exception happened.\nTraceback (most recent call last):\n  File \"parser.py\", line 1\nicalendar.error.BrokenCalendarProperty: invalid value\n"
	const skip = "warning: Skipping local/bad file.ics: invalid value\n"
	const notice = "warning: This event will not be available in khal."
	const block = header + detail + footer
	const end = trace + skip + notice
	const cause = "Unknown exception happened.\nTraceback (most recent call last):\n  File \"reader.py\", line 1\nValueError: invalid input\n"
	const link = "The above exception was the direct cause of the following exception:\n"
	chained := strings.TrimPrefix(end, "Unknown exception happened.\n")
	for _, input := range []string{
		block + end,
		block + cause + link + chained,
		header + "error: ('DTEND', 'Invalid date')\n" + detail + footer + end,
	} {
		got, ok := parseSkipped(nil, []byte(input))
		if !ok || len(got) != 1 || got[0] != "bad file.ics" {
			t.Errorf("expected one skipped file, got %v, %t", got, ok)
		}
	}
	for _, input := range []string{
		header + footer + end,
		header + detail + end,
		detail + footer + end,
		block + trace + notice,
		block + trace + skip,
		strings.Replace(block, "bad file.ics", "other.ics", 1) + end,
		block + strings.Replace(end, "invalid value", "another failure", 1),
		header + detail + "error: failed to load index\n" + footer + end,
		block + "ERROR: failed to load index\n" + end,
		block + "ValueError: unrelated failure\n" + end,
		block + cause + chained,
		block + cause + link + skip + notice,
		block + trace + "ValueError: unrelated failure\n" + skip + notice,
		block + end + "\nerror: independent failure",
	} {
		if _, ok := parseSkipped(nil, []byte(input)); ok {
			t.Errorf("accepted unrelated or incomplete diagnostic: %q", input)
		}
	}
}

func TestSkipTraceChain(t *testing.T) {
	const frame = "Traceback (most recent call last):\n  File \"parser.py\", line 1\n    raise ValueError()\n"
	const first = "Unknown exception happened.\n" + frame + "ValueError: first\n"
	const link = "During handling of the above exception, another exception occurred:\n"
	const last = frame + "ValueError: junk\n"
	const skip = "warning: Skipping local/junk.ics: junk\nwarning: This event will not be available in khal."
	const extra = "ValueError: unrelated failure\n"
	const lookup = frame + "KeyError: 'unknown frequency'\n"
	for _, trace := range []string{last, first + link + last, lookup + link + last, first + link + lookup + link + last} {
		got, ok := parseSkipped(nil, []byte(trace+skip))
		if !ok || len(got) != 1 || got[0] != "junk.ics" {
			t.Fatalf("rejected linked trace: %q", trace)
		}
	}
	second := strings.Replace(skip, "junk.ics", "other.ics", 1)
	got, ok := parseSkipped(nil, []byte(last+skip+"\n"+first+link+last+second))
	if !ok || len(got) != 2 || got[0] != "junk.ics" || got[1] != "other.ics" {
		t.Fatalf("expected two independent skips, got %v, %t", got, ok)
	}
	for _, trace := range []string{
		lookup + last,
		lookup + link,
		lookup + link + frame + extra,
		lookup + link + extra + last,
		lookup + link + last + extra,
		"KeyError: 'unknown frequency'\n" + link + last,
		frame + "KeyError: junk\n",
		frame + "ERROR: unrelated\n" + link + last,
		extra + first + link + last,
		first + extra + link + last,
		first + link + extra + last,
		first + link + last + extra,
		first + last,
		first + link,
		frame + extra,
		"ValueError: junk\n",
		"Traceback (most recent call last):\nValueError: junk\n",
		"  File \"parser.py\", line 1\n" + last,
		"icalendar.error.BrokenCalendarProperty: unrelated\n" + last,
		last + skip + "\n" + extra + last,
		last + skip + "\nwarning: This event will not be available in khal.\n" + last,
	} {
		if _, ok := parseSkipped(nil, []byte(trace+skip)); ok {
			t.Errorf("accepted unlinked or incomplete trace: %q", trace)
		}
	}
}

func TestEvent(t *testing.T) {
	data := newEvent([]string{".", "test", "2026-12-25 10:00", "2026-12-25 11:00", "A,B;C"})
	if components(data)["test"] != 1 || !bytes.Contains(data, []byte(`SUMMARY:A\,B\;C`)) {
		t.Fatal(string(data))
	}
	for _, bad := range [][]byte{data[:len(data)-6], bytes.Repeat(data, 2), bytes.ReplaceAll(data, []byte("UID:test"), []byte("UID:"))} {
		if components(bad) != nil {
			t.Fatal(string(bad))
		}
	}
}

func TestUIDPerEvent(t *testing.T) {
	const master = "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:series\nDTSTART:20261225T100000Z\nRRULE:FREQ=WEEKLY;COUNT=2\nBEGIN:VALARM\nUID:alarm\nEND:VALARM\nEND:VEVENT\n"
	const exception = "BEGIN:VEVENT\nRECURRENCE-ID:20270101T100000Z\n"
	const end = "DTSTART:20270101T110000Z\nEND:VEVENT\nEND:VCALENDAR\n"
	for _, uid := range []string{"UID:series\n", "", "UID:\n", "UID:\nUID:series\n", "UID:series\nUID:series\n"} {
		data := []byte(master + exception + uid + end)
		counts, valid := scanCalendar(data, true)
		if uid == "UID:series\n" {
			if !valid || len(counts) != 1 || counts["series"] != 2 {
				t.Fatalf("expected two events in one series, got %v, %t", counts, valid)
			}
		} else if valid || components(data) != nil {
			t.Errorf("accepted invalid recurrence exception with %q", uid)
		}
	}
}

func TestAmbiguousUIDsRemainReserved(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:\nUID:meeting\nUID:other\nEND:VEVENT\nEND:VCALENDAR\n")
	counts, valid := scanCalendar(data, false)
	if valid || len(counts) != 2 || counts["meeting"] != 1 || counts["other"] != 1 {
		t.Fatalf("expected both nonempty UIDs to remain reserved, got %v, %t", counts, valid)
	}
}

func TestMixedCalendarSource(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:meeting\nEND:VEVENT\nBEGIN:VTODO\nUID:task\nEND:VTODO\nEND:VCALENDAR\n")
	if got := components(data); len(got) != 1 || got["meeting"] != 1 {
		t.Fatalf("expected only the event, got %v", got)
	}
}

func TestMultiUIDSkip(t *testing.T) {
	const warnings = "warning: The .ics file at local/my batch.ics contains multiple UIDs.\n" +
		"warning: This should not occur in vdir .ics files.\n" +
		"warning: If you didn't edit the file by hand, please report a bug at https://github.com/pimutils/khal/issues .\n" +
		"warning: If you want to import it, please use `khal import FILE`.\n"
	const skip = "warning: Skipping local/my batch.ics: \nwarning: This event will not be available in khal."
	const full = warnings + skip
	got, ok := parseSkipped(nil, []byte(full))
	if !ok || len(got) != 1 || got[0] != "my batch.ics" {
		t.Fatalf("expected a single skipped calendar, got %v, %t", got, ok)
	}
	for _, line := range strings.Split(full, "\n") {
		if _, ok := parseSkipped(nil, []byte(strings.Replace(full, line, "", 1))); ok {
			t.Errorf("accepted warning without %q", line)
		}
	}
	for _, input := range []string{
		skip,
		strings.Replace(full, "my batch.ics", "another.ics", 1),
		strings.Replace(full, "Skipping local/my batch.ics: ", "Skipping local/my batch.ics: unrelated", 1),
		"ERROR: failed to load index\n" + full,
		warnings + "ValueError: unrelated\n" + skip,
		full + "\nKeyError: 'UID'",
	} {
		if _, ok := parseSkipped(nil, []byte(input)); ok {
			t.Errorf("accepted unrelated diagnostic: %q", input)
		}
	}
}

func TestSkipDiagnostics(t *testing.T) {
	const notice = "\nwarning: This event will not be available in khal."
	const uid = "Traceback (most recent call last):\n  File \"parser.py\", line 1\nKeyError: 'UID'"
	const skip = "warning: Skipping local/bad-id.ics: 'UID'"
	const recurrence = "warning: never occurs.ics: Unsupported recurrence. UNTIL is before DTSTART."
	for _, tc := range []struct{ stderr, want string }{
		{uid + "\n" + skip + notice, "bad-id.ics"},
		{recurrence + notice, "never occurs.ics"},
		{"warning: another file.ics: Recurrence defined but will never occur." + notice, "another file.ics"},
		{uid, ""},
		{uid + notice, ""},
		{uid + "\nwarning: Skipping local/unrelated.ics: bad" + notice, ""},
		{"KeyError: 'other'\n" + skip + notice, ""},
		{"ERROR: failed to load index\n" + skip + notice, ""},
		{recurrence, ""},
		{"warning: never occurs.ics: unexpected error" + notice, ""},
	} {
		got, ok := parseSkipped(nil, []byte(tc.stderr))
		if ok != (tc.want != "") || ok && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%q: got %v, %t, want %q", tc.stderr, got, ok, tc.want)
		}
	}
}
