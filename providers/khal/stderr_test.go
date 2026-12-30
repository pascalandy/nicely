package khal

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/khal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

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

	// Import exit 0 with recurrence warning maps to USAGE_INVALID without writing.
	dest := t.TempDir()
	src := t.TempDir() + "/until.ics"
	put(t, src, sample)
	fake(t, copyEvent+"\necho 'warning: meeting.ics: Unsupported recurrence. UNTIL is before DTSTART.' >&2\necho 'warning: This event will not be available in khal.' >&2\nexit 0")
	c := testCall(t, dest)
	c.Path, c.Args = "khal import", []string{dest, src}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dest)

	// Read exit 0 accepts documented Python traceback followed by Skipping local/<file>.ics.
	fake(t, `printf '%s\n' \
  'Unknown exception happened.' \
  'Traceback (most recent call last):' \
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

	put(t, dir+"/meeting.ics", "keep")
	check("confirm", testCall(t, dir), contract.ConfirmationRequired, 2)

	dupDir := t.TempDir()
	put(t, dupDir+"/other.ics", sample)
	cDup := testCall(t, dupDir)
	cDup.Flags = map[string]string{"force": "true"}
	check("duplicate", cDup, "KHAL_DUPLICATE_UID", 2)

	// KHAL_OUTPUT_CONFLICT (exit 1) via competing writer.
	for _, jsonMode := range []bool{true, false} {
		confDir := t.TempDir()
		target := confDir + "/meeting.ics"
		put(t, target, "old")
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

	// Partial publication failure must keep stdout empty in both JSON and human modes.
	for _, jsonMode := range []bool{true, false} {
		var stdout, stderr bytes.Buffer
		cPart := testCall(t, dir)
		cPart.JSON, cPart.Stdout, cPart.Stderr = jsonMode, &stdout, &stderr
		partial := client.Result{Outputs: []string{dir + "/first.ics"}, Count: 1}
		problem := provider.Fail(cPart, contract.ConfirmationRequired, "confirm.required", "confirm.hint", map[string]any{"Path": dir + "/second.ics"})
		o := finishError(cPart, partial, &problem)
		if stdout.Len() != 0 {
			t.Fatalf("partial (json=%v): expected empty stdout, got %q", jsonMode, stdout.String())
		}
		if !jsonMode && !strings.Contains(stderr.String(), "first.ics") {
			t.Fatalf("partial human mode: expected saved path on stderr, got %q", stderr.String())
		}
		if data, ok := o.Data.(fields); !ok || data["output"] != dir+"/first.ics" {
			t.Fatalf("partial (json=%v): missing data %+v", jsonMode, o.Data)
		}
	}
}
