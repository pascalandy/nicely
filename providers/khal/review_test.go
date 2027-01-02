package khal

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	copyEvent = `/bin/cp "$9" "${3%/*}/events/meeting.ics"`
	sample    = "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:meeting\nDTSTART:20261225T100000Z\nEND:VEVENT\nEND:VCALENDAR\n"
)

func put(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLateWriter(t *testing.T) {
	reg := registry(t)
	for _, replace := range []bool{false, true} {
		dir := t.TempDir()
		name := dir + "/meeting.ics"
		c := testCall(t, dir)
		c.Flags = map[string]string{"force": "true"}
		want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}
		if replace {
			put(t, name, sample)
			want = contract.Verdict{Lead: "KHAL_OUTPUT_CONFLICT", Exit: 1}
		}
		fake(t, "echo late > '"+name+"'\n"+copyEvent)
		o := handle(t.Context(), c)
		data, err := os.ReadFile(name)
		if got := reg.Decide(o); got != want || err != nil || string(data) != "late\n" {
			t.Fatalf("replace=%v: got %+v (want %+v), err=%v, data=%q", replace, got, want, err, string(data))
		}
	}
}

func TestInvalidWrites(t *testing.T) {
	dir := t.TempDir()
	fake(t, copyEvent)
	put(t, dir+"/file", "not a folder")
	if err := os.Symlink("loop", dir+"/loop"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		index int
		value string
	}{
		{0, dir + "/file"}, {0, dir + "/loop"}, {0, dir + "/" + strings.Repeat("x", 256)}, {0, dir + "/missing/.."}, {1, "a/b"}, {1, strings.Repeat("x", 151)}, {2, "invalid"}, {3, "2026-12-25 09:00"}, {4, "\n"}, {4, "  "},
	} {
		c := testCall(t, dir)
		c.Args[tc.index] = tc.value
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2})
	}
	for _, data := range []string{"", "junk", sample[:50], strings.Replace(sample, "UID:meeting", "UID:", 1)} {
		c := testCall(t, dir)
		c.Path = "khal import"
		c.Args = []string{dir, dir + "/input"}
		put(t, c.Args[1], data)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2})
	}
}

func TestLinkedPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("actual/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("actual/child", "link"); err != nil {
		t.Fatal(err)
	}
	put(t, "-event.ics", sample)
	if err := os.Symlink("../-event.ics", "actual/linked.ics"); err != nil {
		t.Fatal(err)
	}
	c := testCall(t, "link/..")
	c.Path = "khal import"
	c.Args = []string{"link/..", "-event.ics"}
	fake(t, copyEvent)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "KHAL_DUPLICATE_UID", Exit: 2})
	put(t, "-event.ics", strings.Replace(sample, "meeting", "different", 1))
	put(t, "-new.ics", sample)
	c.Args[1] = "-new.ics"
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	for _, dry := range []string{"true", "false"} {
		c.Flags = map[string]string{"dry-run": dry}
		o := handle(t.Context(), c)
		if len(o.Errors) > 0 {
			t.Fatal(o)
		}
		info, err := os.Stat("actual/meeting.ics")
		if dry == "true" && !os.IsNotExist(err) || dry == "false" && (err != nil || info.Mode().Perm() != 0o600) {
			t.Fatal(info, err)
		}
	}
	c.Args[1] = "actual/meeting.ics"
	c.Flags = nil
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2})
}

func TestIncomplete(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/bad.ics", strings.Replace(sample, "UID:meeting", "UID:bad\nRECURRENCE-ID;RANGE=THISANDPRIOR:20261225T100000Z", 1))
	const warning = "warning: Skipping local/bad.ics: The parameter `THISANDPRIOR` is not (and will not be) supported by khal " +
		"(as applications supporting the latest standard MUST NOT create those. Therefore event bad.ics from calendar local will not be shown in khal"
	fake(t, "echo '"+warning+"' >&2\n"+`echo 'warning: This event will not be available in khal.' >&2
echo '[]'`)
	c := testCall(t, dir)
	c.Path = "khal list"
	c.Args = []string{dir, "2026-12-25", "2026-12-25"}
	var b bytes.Buffer
	c.Stdout = &b
	c.JSON = false
	o := handle(t.Context(), c)
	data, ok := o.Data.(fields)
	if !ok || data["complete"] != false || data["timezone"] != "UTC" || !strings.Contains(b.String(), "UTC") || !strings.Contains(b.String(), "bad.ics") {
		t.Fatal(o, b.String())
	}
}

func TestDrift(t *testing.T) {
	dir := t.TempDir()
	put(t, dir+"/source", sample)
	if err := os.Mkdir(dir+"/family", 0o700); err != nil {
		t.Fatal(err)
	}
	fake(t, "echo 'unexpected response'")
	reg := registry(t)
	for op, args := range map[string][]string{
		"list": {dir, "2026-12-25", "2026-12-25"}, "at": {dir, "2026-12-25 10:00"}, "calendar": {dir, "2026-12-25", "2026-12-25"}, "search": {dir, "x"}, "printics": {dir + "/source"}, "printcalendars": {dir}, "import": {dir, dir + "/source"}, "new": testCall(t, dir).Args,
	} {
		c := testCall(t, dir)
		c.Path = "khal " + op
		c.Args = args
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("%s: got %+v, want RUNTIME/1", op, got)
		}
	}
}

func TestInvalidReads(t *testing.T) {
	dir := t.TempDir()
	fake(t, "exit 9")
	reg := registry(t)
	for op, args := range map[string][]string{
		"list": {dir, "2026-12-26", "2026-12-25"}, "calendar": {dir, "invalid", "2026-12-25"}, "at": {dir, "invalid"}, "printics": {dir + "/missing"}, "search": {dir + "/missing", "x"}, "printcalendars": {dir},
	} {
		c := testCall(t, dir)
		c.Path = "khal " + op
		c.Args = args
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.UsageInvalid || got.Exit != 2 {
			t.Fatalf("%s: got %+v, want USAGE_INVALID/2", op, got)
		}
	}
}
