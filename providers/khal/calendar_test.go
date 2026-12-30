package khal

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestPrerequisiteBeforeFolder(t *testing.T) {
	t.Setenv("PATH", "")
	c := testCall(t, t.TempDir()+"/missing")
	for _, op := range []string{"new", "import"} {
		c.Path = "khal " + op
		if op == "import" {
			c.Args = []string{c.Args[0], "missing.ics"}
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78})
	}
}

func TestCalendarNames(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Congés", "My Calendar", "bad\nname"} {
		if err := os.Mkdir(root+"/"+name, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	fake(t, `/usr/bin/grep -Fq '[["My Calendar"]]' "$3" || exit 1
/usr/bin/grep -Fq '[["Congés"]]' "$3" || exit 1
printf 'Congés\nMy Calendar\n'`)
	c := testCall(t, root)
	c.Path = "khal printcalendars"
	c.Args = []string{root}
	o := handle(t.Context(), c)
	data, ok := o.Data.(fields)
	if !ok || data["count"] != 2 || data["complete"] != false || data["text"] != "Congés\nMy Calendar" || !slices.Equal(data["skipped"].([]string), []string{"bad\nname"}) {
		t.Fatal(o)
	}
}

func TestDestinationLink(t *testing.T) {
	root := t.TempDir()
	target := root + "/target"
	put(t, target, sample)
	if err := os.Symlink(target, root+"/meeting.ics"); err != nil {
		t.Fatal(err)
	}
	put(t, root+"/input", sample)
	fake(t, copyEvent)
	for _, op := range []string{"new", "import"} {
		c := testCall(t, root)
		c.Path = "khal " + op
		if op == "import" {
			c.Args = []string{root, root + "/input"}
		}
		for _, force := range []string{"false", "true"} {
			c.Flags = map[string]string{"force": force}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, target)
		}
	}
	if _, err := os.Readlink(root + "/meeting.ics"); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewShapes(t *testing.T) {
	root := t.TempDir()
	c := testCall(t, root)
	c.Path = "khal printics"
	c.Args = []string{root + "/event.ics"}
	fake(t, `echo "0 events found in $6"`)
	reg := registry(t)
	for _, data := range []string{"", "junk", sample[:40]} {
		put(t, c.Args[0], data)
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.UsageInvalid || got.Exit != 2 {
			t.Fatalf("data %q: got %+v, want USAGE_INVALID/2", data, got)
		}
	}
	put(t, c.Args[0], "BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n")
	o := handle(t.Context(), c)
	if data, ok := o.Data.(fields); !ok || data["count"] != 0 {
		t.Fatal(o)
	}
}

func TestImportDiagnostics(t *testing.T) {
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path = "khal import"
	c.Args = []string{dir, dir + "/input"}
	for _, tc := range []struct {
		property, diagnostic string
		code                 contract.Code
		exit                 contract.ExitCode
	}{
		{"DURATION:NOTADURATION", "icalendar.error.BrokenCalendarProperty: broken DURATION", contract.UsageInvalid, 2},
		{"RRULE:FREQ=NEVER;COUNT=2", "  File /usr/lib/dateutil/rrule.py\nValueError: invalid FREQ", contract.UsageInvalid, 2},
		{"SUMMARY:Bad", "  File \"icalendar/parser/content_line.py\", line 223, in raw_parts\nValueError: invalid content line", contract.UsageInvalid, 2},
		{"SUMMARY:Bad", "critical: An error occurred when trying to import the file from start.ics", contract.UsageInvalid, 2},
		{"SUMMARY:Valid", "  File \"/usr/lib/icalendar/parser.py\", line 10\nKeyError: missing", contract.Runtime, 1},
		{"SUMMARY:Valid", "ValueError: unrelated error", contract.Runtime, 1},
		{"SUMMARY:Valid", "PermissionError: cannot write index", contract.Runtime, 1},
	} {
		put(t, c.Args[1], strings.Replace(sample, "END:VEVENT", tc.property+"\nEND:VEVENT", 1))
		fake(t, "echo '"+tc.diagnostic+"' >&2\nexit 1")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: tc.exit}, dir)
	}
}

// TestUnusableNames proves that a name that Khal cannot hold never hides its neighbors, also when no other name is left.
func TestUnusableNames(t *testing.T) {
	odd := []string{"\x1b[31mred", " ", "a\"]] # b", "end "}
	for _, others := range [][]string{{"Work"}, nil} {
		root := t.TempDir()
		for _, name := range slices.Concat(odd, others) {
			if err := os.Mkdir(root+"/"+name, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		fake(t, "echo Work")
		c := testCall(t, root)
		c.Path, c.Args, c.JSON = "khal printcalendars", []string{root}, false
		var stdout bytes.Buffer
		c.Stdout = &stdout
		data, ok := handle(t.Context(), c).Data.(fields)
		if !ok || data["count"] != len(others) || data["complete"] != false || !slices.Equal(slices.Sorted(slices.Values(data["skipped"].([]string))), slices.Sorted(slices.Values(odd))) {
			t.Fatal(data)
		}
		if strings.Contains(stdout.String(), "khal.view") || strings.Contains(stdout.String(), "Work") != (others != nil) {
			t.Fatal(stdout.String())
		}
	}
}
