package khal

import (
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestRulePrevalidation(t *testing.T) {
	dir := t.TempDir()
	// Fail loudly if Khal is ever invoked on a rejected rule.
	fake(t, "exit 99")
	badRules := []string{
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;INTERVAL=0\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;INTERVAL=-1\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;COUNT=0\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;COUNT=-2\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;INTERVAL=abc\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;COUNT=abc\nEND:VEVENT", 1),
		strings.Replace(sample, "END:VEVENT", "EXRULE:FREQ=DAILY;INTERVAL=0\nEND:VEVENT", 1),
		"BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VTIMEZONE\nTZID:Bad/Zone\nBEGIN:STANDARD\nDTSTART:19701101T020000\nRRULE:FREQ=YEARLY;INTERVAL=0\nEND:STANDARD\nEND:VTIMEZONE\nBEGIN:VEVENT\nUID:tz\nDTSTART:20261225T100000Z\nEND:VEVENT\nEND:VCALENDAR\n",
	}
	input := dir + "/badrule.ics"
	reg := registry(t)
	for i, ics := range badRules {
		put(t, input, ics)
		c := testCall(t, dir)
		c.Path, c.Args = "khal import", []string{dir, input}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
		c.Path, c.Args = "khal printics", []string{input}
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.UsageInvalid || got.Exit != 2 {
			t.Fatalf("case %d printics: got %+v", i, got)
		}
	}
}

func TestSearchQueryRefusal(t *testing.T) {
	dir := t.TempDir()
	fake(t, "exit 99")
	reg := registry(t)
	for _, query := range []string{"", "   ", "\t\n", "a\x00b"} {
		c := testCall(t, dir)
		c.Path, c.Args = "khal search", []string{dir, query}
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.UsageInvalid || got.Exit != 2 {
			t.Fatalf("query %q: got %+v", query, got)
		}
	}
}

func TestEnvIsolation(t *testing.T) {
	dir := t.TempDir()
	for k, v := range map[string]string{
		"PYTHONPATH": "/evil", "PYTHONHOME": "/evil", "PYTHONSTARTUP": "/evil",
		"PYTHONINSPECT": "1", "PYTHONWARNINGS": "always",
		"CLICOLOR_FORCE": "1", "FORCE_COLOR": "1",
		"LC_ALL": "fr_FR.UTF-8", "TZ": "America/New_York",
		"XDG_CONFIG_HOME": "/evil", "XDG_DATA_HOME": "/evil", "XDG_CACHE_HOME": "/evil",
	} {
		t.Setenv(k, v)
	}
	fake(t, `
for v in PYTHONPATH PYTHONHOME PYTHONSTARTUP PYTHONINSPECT PYTHONWARNINGS CLICOLOR_FORCE FORCE_COLOR; do
  eval "val=\${$v-__UNSET__}"
  [ "$val" = "__UNSET__" ] || { echo "leaked $v=$val" >&2; exit 2; }
done
[ "$LC_ALL" = "C" ] || exit 3
[ "$COLUMNS" = "1000000" ] || exit 4
[ "$TZ" = "UTC" ] || exit 5
[ "$PYTHONNOUSERSITE" = "1" ] || exit 6
[ "$PYTHONUTF8" = "1" ] || exit 7
[ "$PYTHONIOENCODING" = "utf-8" ] || exit 8
[ "$NO_COLOR" = "1" ] || exit 9
tmp="${3%/*}"
[ "$HOME" = "$tmp" ] && [ "$XDG_CONFIG_HOME" = "$tmp" ] && [ "$XDG_DATA_HOME" = "$tmp" ] && [ "$XDG_CACHE_HOME" = "$tmp" ] || exit 10
echo '[]'
`)
	c := testCall(t, dir)
	c.Path, c.Args = "khal list", []string{dir, "2026-12-25", "2026-12-25"}
	o := handle(t.Context(), c)
	if len(o.Errors) > 0 {
		t.Fatalf("unexpected env isolation failure: %+v", o.Errors)
	}
}

func TestDashPrinticsAndTruncatedOutput(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	put(t, "-dash.ics", sample)
	fake(t, `printf '1 events found in %s\n2026-12-25 10:00-2026-12-25 11:00 Workshop\n' "$6"`)
	c := testCall(t, dir)
	c.Path, c.Args = "khal printics", []string{"-dash.ics"}
	o := handle(t.Context(), c)
	if len(o.Errors) > 0 || o.Data.(fields)["count"] != 1 {
		t.Fatalf("dash printics: %+v", o)
	}

	// Tool exits 0 with truncated output file: must fail RUNTIME and keep dir clean.
	outDir := t.TempDir()
	fake(t, `printf 'BEGIN:VCALENDAR\n' > "${3%/*}/events/meeting.ics"`)
	c = testCall(t, outDir)
	o = handle(t.Context(), c)
	if got := registry(t).Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatalf("truncated import: got %+v", got)
	}
	if entries, err := os.ReadDir(outDir); err != nil || len(entries) != 0 {
		t.Fatalf("expected clean output dir, got %v %v", entries, err)
	}
}
