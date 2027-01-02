package client

import (
	"bytes"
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

func TestMixedCalendarSource(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:meeting\nEND:VEVENT\nBEGIN:VTODO\nUID:task\nEND:VTODO\nEND:VCALENDAR\n")
	if got := components(data); len(got) != 1 || got["meeting"] != 1 {
		t.Fatalf("expected only the event, got %v", got)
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
		got, ok := parseSkipped([]byte(tc.stderr))
		if ok != (tc.want != "") || ok && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%q: got %v, %t, want %q", tc.stderr, got, ok, tc.want)
		}
	}
}
