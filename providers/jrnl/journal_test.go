package jrnl

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/jrnl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestConflictDuringAdd(t *testing.T) {
	dir, config := diary(t)
	journal := filepath.Join(dir, "journal.txt")
	// Another program saves the journal while jrnl works on the copy.
	fake(t, answer(oneEntry), answer(oneEntry, newEntry), saves+"; echo other >> '"+journal+"'")
	call := provider.Call{Path: "jrnl add", Args: []string{"B"}, Flags: map[string]string{"config": config}, JSON: true, Printer: testPrinter(t)}
	if v := registry(t).Decide(handleAdd(t.Context(), call)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	holds(t, journal, oneText+"other\n")
}

func TestConflictOnNewJournal(t *testing.T) {
	dir, config := diary(t)
	journal := filepath.Join(dir, "new.txt")
	// Another program makes the missing journal first.
	fake(t, answer(newEntry), answer(newEntry), "echo other > '"+journal+"'")
	call := provider.Call{Path: "jrnl add", Args: []string{"B"}, Flags: map[string]string{"config": config, "journal": "new"}, JSON: true, Printer: testPrinter(t)}
	if v := registry(t).Decide(handleAdd(t.Context(), call)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
	holds(t, journal, "other\n")
}

func TestUnreadDate(t *testing.T) {
	dir, config := diary(t)
	journal := filepath.Join(dir, "journal.txt")
	today := strings.Replace(newEntry, "2026-01-03", time.Now().Format(time.DateOnly), 1)
	moved := strings.Replace(newEntry, "2026-01-03", "2026-01-04", 1)
	both, call := answer(oneEntry, today), provider.Call{Path: "jrnl search", Flags: map[string]string{"config": config}, JSON: true, Printer: testPrinter(t)}
	for _, tc := range []struct {
		name, other string
		want        contract.Code
	}{
		{"a written date", both, ""},
		{"a date that moves with the zone", answer(oneEntry, moved), client.CodeInvalidJournal},
	} {
		fake(t, both, both, "exit 9")
		// Only the second read has another time zone.
		script := filepath.Join(os.Getenv("PATH"), "jrnl")
		raw, err := os.ReadFile(script)
		if err != nil {
			t.Fatal(err)
		}
		zone := `case "$TZ" in UTC12|UTC-14) printf '%s' '` + tc.other + `'; exit 0 ;; esac` + "\n"
		if err := os.WriteFile(script, bytes.Replace(raw, []byte("dir=${2%/*}\n"), []byte("dir=${2%/*}\n"+zone), 1), 0o700); err != nil { //nolint:gosec // The fake program must run.
			t.Fatal(err)
		}
		if v := registry(t).Decide(handleSearch(t.Context(), call)); v.Lead != tc.want {
			t.Errorf("%s: got %+v", tc.name, v)
		}
	}
	holds(t, journal, oneText)
}

// The date behind a star is the one that jrnl read without the star.
func TestStarredDate(t *testing.T) {
	_, config := diary(t)
	log := filepath.Join(t.TempDir(), "log")
	star := strings.Replace(newEntry, `"starred":false`, `"starred":true`, 1)
	fake(t, answer(oneEntry), answer(oneEntry, star), `echo "$last" > '`+log+`'`)
	call := provider.Call{Path: "jrnl add", Args: []string{"B"}, Flags: map[string]string{"config": config, "date": "2026-01-03T09:00", "starred": "true", "dry-run": "true"}, JSON: true, Printer: testPrinter(t)}
	for line, want := range map[string]contract.Code{"[2026-01-03 09:00:00]": "", "[0012-01-03 09:00:00]": client.CodeDateNotRead, "[2026-12-25 09:00:00] 2026-01-03T09:00:": client.CodeDateNotRead} {
		t.Setenv("DATE_LINE", line)
		if v := registry(t).Decide(handleAdd(t.Context(), call)); v.Lead != want {
			t.Errorf("%s: got %+v", line, v)
		}
	}
	holds(t, log, "2026-01-03 09:00:00 *: B\n")
}

func TestPaths(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	dir, config := diary(t)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	fake(t, answer(oneEntry), "", `printf '# 2026 A\nx\n' > "$last"`)
	call := provider.Call{Path: "jrnl export", Flags: map[string]string{"config": config}, JSON: true, Printer: testPrinter(t)}
	for output, file := range map[string]string{"-out.md": "-out.md", "link/../a.md": "real/a.md"} {
		call.Args = []string{output}
		if out := handleExport(t.Context(), call); len(out.Errors) != 0 {
			t.Fatalf("%s: %+v", output, out)
		}
		holds(t, file, "# 2026 A\nx\n")
		if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s ignores the umask: %v", file, err)
		}
	}
	call.Args = []string{"none/../b.md"}
	check(t, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}
