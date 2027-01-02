package khal

import (
	"bytes"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestErrorBeforeSkip(t *testing.T) {
	fake(t, `printf 'ERROR: failed to load index\nwarning: Skipping local/bad.ics: bad\n' >&2
echo '[]'`)
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path, c.Args = "khal list", []string{dir, "2026-12-25", "2026-12-25"}
	if got := registry(t).Decide(handle(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatalf("unexpected diagnostic before skip: got %+v", got)
	}
}

func TestExitZeroStderrHandling(t *testing.T) {
	reg := registry(t)
	dir := t.TempDir()
	put(t, dir+"/source.ics", sample)
	if err := os.Mkdir(dir+"/work", 0o700); err != nil {
		t.Fatal(err)
	}

	// Unexpected stderr on exit 0 must fail with RUNTIME across all 8 operations.
	for op, args := range map[string][]string{
		"list":           {dir, "2026-12-25", "2026-12-25"},
		"at":             {dir, "2026-12-25 10:00"},
		"search":         {dir, "Workshop"},
		"calendar":       {dir, "2026-12-25", "2026-12-25"},
		"printcalendars": {dir},
		"printics":       {dir + "/source.ics"},
		"new":            {dir, "run-1", "2026-12-25 10:00", "2026-12-25 11:00", "Title"},
		"import":         {dir, dir + "/source.ics"},
	} {
		fake(t, "echo 'unexpected warning on stderr' >&2\necho '[]'\nexit 0")
		c := testCall(t, dir)
		c.Path, c.Args = "khal "+op, args
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("%s unexpected stderr: got %+v", op, got)
		}
	}

	// Import exit 0 with cited import diagnostic maps to USAGE_INVALID without writing.
	dest := t.TempDir()
	src := t.TempDir() + "/bad.ics"
	put(t, src, sample)
	fake(t, copyEvent+"\necho 'warning: Error when trying to import the event meeting' >&2\nexit 0")
	c := testCall(t, dest)
	c.Path, c.Args = "khal import", []string{dest, src}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dest)

	// Import exit 0 with unrecognized stderr stays RUNTIME without writing.
	fake(t, copyEvent+"\necho 'warning: meeting.ics: Unsupported recurrence. UNTIL is before DTSTART.' >&2\necho 'warning: This event will not be available in khal.' >&2\nexit 0")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dest)

	// Read exit 0 accepts the indexer's traceback for a skipped snapshot file.
	put(t, dir+"/bad.ics", "junk")
	fake(t, `printf '%s\n' \
  'Unknown exception happened.' \
  'Traceback (most recent call last):' \
  '  File "/usr/lib/khal/khalendar/khalendar.py", line 405, in _update_vevent' \
  '  File "/usr/lib/khal/khalendar/backend.py", line 225, in update' \
  '  File "/usr/lib/khal/icalendar.py", line 550, in cal_from_ics' \
  '  File "/usr/lib/icalendar/parser.py", line 10, in parse' \
  '    raise ValueError("bad")' \
  'ValueError: bad' \
  'warning: Skipping local/bad.ics: bad' \
  'warning: This event will not be available in khal.' >&2
echo '[]'`)
	c = testCall(t, dir)
	c.Path, c.Args = "khal list", []string{dir, "2026-12-25", "2026-12-25"}
	o := handle(t.Context(), c)
	if len(o.Errors) > 0 {
		t.Fatalf("valid skip traceback failed: %+v", o.Errors)
	}
	data := o.Data.(fields)
	if data["complete"] != false || len(data["skipped"].([]string)) != 1 || data["skipped"].([]string)[0] != "bad.ics" {
		t.Fatalf("unexpected skipped data: %+v", data)
	}

	// Read exit 0 accepts direct recurrence skip warning followed by unavailability notice.
	fake(t, `printf 'warning: u1.ics: Unsupported recurrence. UNTIL is before DTSTART.\nwarning: This event will not be available in khal.\n' >&2
echo '[]'`)
	o = handle(t.Context(), c)
	if len(o.Errors) > 0 || o.Data.(fields)["skipped"].([]string)[0] != "u1.ics" {
		t.Fatalf("direct skip warning failed: %+v", o)
	}

	// Read exit 0 rejects a bare traceback without a skip warning.
	fake(t, `printf 'Traceback (most recent call last):\n  File "a.py", line 1\nValueError: oops\n' >&2
echo '[]'`)
	o = handle(t.Context(), c)
	if got := reg.Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatalf("bare traceback: got %+v", got)
	}
}

func TestSilentStdoutOnErrors(t *testing.T) {
	reg := registry(t)
	check := func(name string, c provider.Call, wantLead contract.Code, wantExit contract.ExitCode) {
		t.Helper()
		for _, jsonMode := range []bool{true, false} {
			var stdout, stderr bytes.Buffer
			call := c
			call.JSON, call.Stdout, call.Stderr = jsonMode, &stdout, &stderr
			o := handle(t.Context(), call)
			got := reg.Decide(o)
			if got.Lead != wantLead || got.Exit != wantExit {
				t.Fatalf("%s (json=%v): got %+v, want %s/%d", name, jsonMode, got, wantLead, wantExit)
			}
			if stdout.Len() != 0 {
				t.Fatalf("%s (json=%v): expected empty stdout on error, got %q", name, jsonMode, stdout.String())
			}
		}
	}

	dir := t.TempDir()
	t.Setenv("PATH", "")
	check("prereq", testCall(t, dir), contract.PrereqMissing, 78)

	fake(t, copyEvent)
	cSearch := testCall(t, dir)
	cSearch.Path, cSearch.Args = "khal search", []string{dir, "  "}
	check("usage", cSearch, contract.UsageInvalid, 2)

	put(t, dir+"/meeting.ics", sample)
	check("confirm", testCall(t, dir), contract.ConfirmationRequired, 2)

	mismatchDir := t.TempDir()
	put(t, mismatchDir+"/meeting.ics", "damaged")
	cMismatch := testCall(t, mismatchDir)
	cMismatch.Flags = map[string]string{"force": "true"}
	check("mismatch", cMismatch, "KHAL_UID_MISMATCH", 2)

	dupDir := t.TempDir()
	put(t, dupDir+"/other.ics", sample)
	cDup := testCall(t, dupDir)
	cDup.Flags = map[string]string{"force": "true"}
	check("duplicate", cDup, "KHAL_DUPLICATE_UID", 2)

	// KHAL_OUTPUT_CONFLICT (exit 1) via competing writer.
	for _, jsonMode := range []bool{true, false} {
		confDir := t.TempDir()
		target := confDir + "/meeting.ics"
		put(t, target, sample)
		fake(t, "echo late > '"+target+"'\n"+copyEvent)
		var stdout, stderr bytes.Buffer
		cConf := testCall(t, confDir)
		cConf.Flags = map[string]string{"force": "true"}
		cConf.JSON, cConf.Stdout, cConf.Stderr = jsonMode, &stdout, &stderr
		o := handle(t.Context(), cConf)
		got := reg.Decide(o)
		if got.Lead != "KHAL_OUTPUT_CONFLICT" || got.Exit != 1 || stdout.Len() != 0 {
			t.Fatalf("conflict (json=%v): verdict=%+v stdout=%q", jsonMode, got, stdout.String())
		}
	}
}
