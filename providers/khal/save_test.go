package khal

import (
	"io"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/khal/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

type raceReader struct {
	once bool
	hook func()
	r    io.Reader
}

func (r *raceReader) Read(p []byte) (int, error) {
	if !r.once {
		r.once = true
		r.hook()
	}
	return r.r.Read(p)
}

func TestUIDMismatch(t *testing.T) {
	differentUID := strings.Replace(sample, "UID:meeting", "UID:unrelated", 1)
	multiUID := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:meeting\nDTSTART:20261225T100000Z\nEND:VEVENT\nBEGIN:VEVENT\nUID:other\nDTSTART:20261226T100000Z\nEND:VEVENT\nEND:VCALENDAR\n"
	damagedICS := "not a valid ics file\n"

	type fixture struct{ name, content string }
	cases := []fixture{
		{"different-uid", differentUID},
		{"multi-uid", multiUID},
		{"damaged-ics", damagedICS},
	}
	for _, tc := range []fixture{
		{"missing", ""},
		{"empty", "UID:\n"},
		{"blank", "UID:  \n"},
		{"empty-first", "UID:\nUID:meeting\n"},
		{"empty-last", "UID:meeting\nUID:\n"},
		{"same-twice", "UID:meeting\nUID:meeting\n"},
		{"other-first", "UID:other\nUID:meeting\n"},
		{"other-last", "UID:meeting\nUID:other\n"},
		{"parameterized-empty", "uid;VALUE=TEXT:\nUID:meeting\n"},
		{"nested-event", "UID:meeting\nBEGIN:VEVENT\nEND:VEVENT\nUID:meeting\n"},
	} {
		cases = append(cases, fixture{tc.name, strings.Replace(sample, "UID:meeting\n", tc.content, 1)})
	}
	for _, kind := range []string{"VTODO", "VJOURNAL", "VFREEBUSY", "X-CUSTOM"} {
		extra := "BEGIN:" + kind + "\nUID:other\nEND:" + kind + "\n"
		cases = append(cases, fixture{kind, strings.Replace(sample, "END:VCALENDAR", extra+"END:VCALENDAR", 1)})
	}

	fake(t, copyEvent)
	for _, tc := range cases {
		for _, op := range []string{"new", "import"} {
			for _, force := range []string{"false", "true"} {
				t.Run(tc.name+"/"+op+"/force="+force, func(t *testing.T) {
					dir := t.TempDir()
					dest := dir + "/meeting.ics"
					put(t, dest, tc.content)
					input := t.TempDir() + "/incoming.ics"
					put(t, input, sample)

					c := testCall(t, dir)
					c.Path = "khal " + op
					if op == "import" {
						c.Args = []string{dir, input}
					}
					c.Flags = map[string]string{"force": force}

					providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "KHAL_UID_MISMATCH", Exit: 2}, dir)

					got, err := os.ReadFile(dest)
					if err != nil || string(got) != tc.content {
						t.Fatalf("destination modified: err=%v got=%q want=%q", err, string(got), tc.content)
					}
				})
			}
		}
	}
}

func TestDuplicateWithInvalidRecurrence(t *testing.T) {
	fake(t, copyEvent)
	for _, op := range []string{"new", "import"} {
		t.Run(op, func(t *testing.T) {
			dir := t.TempDir()
			put(t, dir+"/old.ics", strings.Replace(sample, "END:VEVENT", "RRULE:FREQ=DAILY;INTERVAL=0\nEND:VEVENT", 1))
			c := testCall(t, dir)
			if op == "import" {
				input := t.TempDir() + "/incoming.ics"
				put(t, input, sample)
				c.Path, c.Args = "khal import", []string{dir, input}
			}
			c.Flags = map[string]string{"force": "true"}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "KHAL_DUPLICATE_UID", Exit: 2}, dir)
		})
	}
}

func TestMultiFileLateCollision(t *testing.T) {
	reg := registry(t)
	evA := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:alpha\nDTSTART:20261225T100000Z\nDTEND:20261225T110000Z\nSUMMARY:Alpha\nEND:VEVENT\nEND:VCALENDAR\n"
	evB := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:beta\nDTSTART:20261226T100000Z\nDTEND:20261226T110000Z\nSUMMARY:Beta\nEND:VEVENT\nEND:VCALENDAR\n"
	batch := "BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT\nUID:alpha\nDTSTART:20261225T100000Z\nDTEND:20261225T110000Z\nSUMMARY:AlphaNew\nEND:VEVENT\nBEGIN:VEVENT\nUID:beta\nDTSTART:20261226T100000Z\nDTEND:20261226T110000Z\nSUMMARY:BetaNew\nEND:VEVENT\nEND:VCALENDAR\n"

	t.Run("late-create", func(t *testing.T) {
		dir := t.TempDir()
		src := t.TempDir() + "/batch.ics"
		put(t, src, batch)
		fake(t, `/bin/cat > "${3%/*}/events/alpha.ics" <<'EOF'
`+evA+`EOF
/bin/cat > "${3%/*}/events/beta.ics" <<'EOF'
`+evB+`EOF
printf 'competing-create' > '`+dir+`/beta.ics'`)

		c := testCall(t, dir)
		c.Path, c.Args = "khal import", []string{dir, src}
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.ConfirmationRequired || got.Exit != 2 {
			t.Fatalf("got %+v, want CONFIRMATION_REQUIRED/2", got)
		}
		if _, err := os.Stat(dir + "/alpha.ics"); !os.IsNotExist(err) {
			t.Fatalf("alpha.ics should not exist after collision, err=%v", err)
		}
		if got, err := os.ReadFile(dir + "/beta.ics"); err != nil || string(got) != "competing-create" {
			t.Fatalf("beta.ics changed: %q %v", string(got), err)
		}
	})

	t.Run("late-modify-force", func(t *testing.T) {
		dir := t.TempDir()
		src := t.TempDir() + "/batch.ics"
		put(t, src, batch)
		put(t, dir+"/alpha.ics", evA)
		put(t, dir+"/beta.ics", evB)
		fake(t, `/bin/cat > "${3%/*}/events/alpha.ics" <<'EOF'
`+strings.Replace(evA, "Alpha", "AlphaNew", 1)+`EOF
/bin/cat > "${3%/*}/events/beta.ics" <<'EOF'
`+strings.Replace(evB, "Beta", "BetaNew", 1)+`EOF
printf 'competing-modify' > '`+dir+`/beta.ics'`)

		c := testCall(t, dir)
		c.Path, c.Args = "khal import", []string{dir, src}
		c.Flags = map[string]string{"force": "true"}
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != "KHAL_OUTPUT_CONFLICT" || got.Exit != 1 {
			t.Fatalf("got %+v, want KHAL_OUTPUT_CONFLICT/1", got)
		}
		if got, err := os.ReadFile(dir + "/alpha.ics"); err != nil || string(got) != evA {
			t.Fatalf("alpha.ics changed: %q %v", string(got), err)
		}
		if got, err := os.ReadFile(dir + "/beta.ics"); err != nil || string(got) != "competing-modify" {
			t.Fatalf("beta.ics changed: %q %v", string(got), err)
		}
	})

	t.Run("post-preflight-publish-collision", func(t *testing.T) {
		dir := t.TempDir()
		src := t.TempDir() + "/batch.ics"
		put(t, src, batch)
		put(t, dir+"/beta.ics", evB)
		fake(t, `/bin/cat > "${3%/*}/events/alpha.ics" <<'EOF'
`+strings.Replace(evA, "Alpha", "AlphaNew", 1)+`EOF
/bin/cat > "${3%/*}/events/beta.ics" <<'EOF'
`+strings.Replace(evB, "Beta", "BetaNew", 1)+`EOF`)

		c := testCall(t, dir)
		c.Path, c.Args = "khal import", []string{dir, src}
		c.Mode = contract.Interactive
		c.Stdout = io.Discard
		c.Stdin = &raceReader{
			hook: func() { put(t, dir+"/alpha.ics", "competing-race") },
			r:    strings.NewReader("y\n"),
		}
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != contract.ConfirmationRequired || got.Exit != 2 {
			t.Fatalf("got %+v, want CONFIRMATION_REQUIRED/2", got)
		}
		if o.Data != nil {
			t.Fatalf("expected no partial data on atomic rollback, got %+v", o.Data)
		}
		if got, err := os.ReadFile(dir + "/alpha.ics"); err != nil || string(got) != "competing-race" {
			t.Fatalf("alpha.ics changed: %q %v", string(got), err)
		}
		if got, err := os.ReadFile(dir + "/beta.ics"); err != nil || string(got) != evB {
			t.Fatalf("beta.ics changed: %q %v", string(got), err)
		}
	})
}

func TestUmaskAndModePreservation(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	dir := t.TempDir()
	fake(t, copyEvent)

	cNew := testCall(t, dir)
	if o := handle(t.Context(), cNew); len(o.Errors) > 0 {
		t.Fatalf("khal new failed: %+v", o.Errors)
	}
	if fi, err := os.Stat(dir + "/meeting.ics"); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("khal new mode: %v %v, want 0600", fi, err)
	}

	dir2 := t.TempDir()
	src := t.TempDir() + "/world.ics"
	put(t, src, sample)
	if err := os.Chmod(src, 0o644); err != nil {
		t.Fatal(err)
	}
	cImp := testCall(t, dir2)
	cImp.Path, cImp.Args = "khal import", []string{dir2, src}
	if o := handle(t.Context(), cImp); len(o.Errors) > 0 {
		t.Fatalf("khal import failed: %+v", o.Errors)
	}
	if fi, err := os.Stat(dir2 + "/meeting.ics"); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("khal import mode: %v %v, want 0600", fi, err)
	}

	if err := os.Chmod(dir2+"/meeting.ics", 0o640); err != nil {
		t.Fatal(err)
	}
	cImp.Flags = map[string]string{"force": "true"}
	if o := handle(t.Context(), cImp); len(o.Errors) > 0 {
		t.Fatalf("khal import --force failed: %+v", o.Errors)
	}
	if fi, err := os.Stat(dir2 + "/meeting.ics"); err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("khal import replace mode: %v %v, want 0640", fi, err)
	}
}

func TestEventFieldPresence(t *testing.T) {
	reg := registry(t)
	dir := t.TempDir()
	c := testCall(t, dir)
	c.Path, c.Args = "khal list", []string{dir, "2026-12-25", "2026-12-25"}

	for _, tc := range []struct {
		name string
		json string
	}{
		{"missing-title", `[{"uid":"test","start":"2026-12-25 10:00","end":"2026-12-25 11:00"}]`},
		{"null-title", `[{"uid":"test","title":null,"start":"2026-12-25 10:00","end":"2026-12-25 11:00"}]`},
		{"missing-uid", `[{"title":"Workshop","start":"2026-12-25 10:00","end":"2026-12-25 11:00"}]`},
		{"missing-start", `[{"uid":"test","title":"Workshop","end":"2026-12-25 11:00"}]`},
		{"missing-end", `[{"uid":"test","title":"Workshop","start":"2026-12-25 10:00"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "printf '%s\\n' '"+tc.json+"'")
			o := handle(t.Context(), c)
			if got := reg.Decide(o); got.Lead != contract.Runtime || got.Exit != 1 {
				t.Fatalf("%s: got %+v, want RUNTIME/1", tc.name, got)
			}
		})
	}

	t.Run("explicit-empty-title", func(t *testing.T) {
		fake(t, `printf '%s\n' '[{"uid":"test","title":"","start":"2026-12-25 10:00","end":"2026-12-25 11:00"}]'`)
		o := handle(t.Context(), c)
		if got := reg.Decide(o); got.Lead != "" || got.Exit != 0 {
			t.Fatalf("explicit empty title failed: verdict=%+v errors=%+v", got, o.Errors)
		}
		events := o.Data.(fields)["events"].([]client.Event)
		if len(events) != 1 || events[0].Title != "" || events[0].UID != "test" {
			t.Fatalf("unexpected events: %+v", events)
		}
	})
}
