package jrnl

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/jrnl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	oneText  = "[2026-01-02 09:00] A\nx\n"
	oneEntry = `{"title":"A","body":"x","date":"2026-01-02","time":"09:00","tags":[],"starred":false}`
	newEntry = `{"title":"B","body":"","date":"2026-01-03","time":"09:00","tags":[],"starred":false}`
	starred  = `{"title":"A","body":"x","date":"2026-01-02","time":"09:00","tags":[],"starred":true}`
)

func answer(entries ...string) string {
	return `{"tags":{},"entries":[` + strings.Join(entries, ",") + `]}`
}

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

const probe = `{"title":"ncly","body":"","date":"1970-01-01","time":"01:01","tags":[],"starred":false}`

// probed puts the probe before the entries of an answer, as jrnl reads the copy with the probe.
func probed(before string) string {
	if strings.Contains(before, `"ncly"`) {
		return before
	}
	return strings.Replace(strings.Replace(before, `"entries":[`, `"entries":[`+probe+",", 1), ",]", "]", 1)
}

// fake installs a jrnl that prints before as JSON, and after once its mode ran.
// The mode script finds the last argument in $last and the config in $2.
func fake(t *testing.T, before, after, mode string) {
	t.Helper()
	// The script gets no PATH, so it uses only what the shell itself holds.
	script := `#!/bin/sh
for last; do :; done
[ "$1" = --version ] && { echo 'jrnl v4.6'; exit 0; }
dir=${2%/*}
if [ "$last" = json ]; then
  case "$2" in
  *input-probe.yaml) printf '%s' '` + answer(probe, newEntry) + `'; exit 0 ;;
  *-probe.yaml) printf '%s' '` + probed(before) + `'; exit 0 ;;
  esac
  if [ -e "$dir/ran" ]; then printf '%s' '` + after + `'; else printf '%s' '` + before + `'; fi
  exit 0
fi
case "$2" in *date.yaml) printf '%s x\n' "${DATE_LINE:-[2026-01-02 09:00:00]}" > "$dir/date.txt"; exit 0 ;; esac
: > "$dir/ran"
` + mode + "\n"
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "jrnl"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v, want %q", path, got, err, want)
	}
}

// diary makes a folder with a config and its journals.
func diary(t *testing.T) (dir, config string) {
	t.Helper()
	dir = t.TempDir()
	write(t, filepath.Join(dir, "journal.txt"), oneText)
	write(t, filepath.Join(dir, "notes.txt"), "Shopping list\n")
	write(t, filepath.Join(dir, "latin.txt"), "[2026-01-02 09:00] caf\xe9\n")
	if err := os.Mkdir(filepath.Join(dir, "day.dayone"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling.txt")); err != nil {
		t.Fatal(err)
	}
	config = write(t, filepath.Join(dir, "jrnl.yaml"), strings.ReplaceAll(`timeformat: '%Y-%m-%d %H:%M'
journals:
  default: DIR/journal.txt
  new: DIR/new.txt
  notes: DIR/notes.txt
  latin: DIR/latin.txt
  folder: DIR
  dayone: DIR/day.dayone
  lost: DIR/none/x.txt
  dangling: DIR/dangling.txt
  secret: {journal: DIR/journal.txt, encrypt: true}
`, "DIR", dir))
	return dir, config
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	dir, config := diary(t)
	args := map[string][]string{
		"jrnl add": {"B"}, "jrnl import": {filepath.Join(dir, "journal.txt")},
		"jrnl export": {filepath.Join(dir, "out.md")}, "jrnl split": {dir},
	}
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		call := provider.Call{Path: path, Args: args[path], Flags: map[string]string{"config": config}, Printer: testPrinter(t)}
		check(t, call, want, dir)
	}
}

// check compares the run with the dry run, which only the writing commands have.
func check(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	switch call.Path {
	case "jrnl add", "jrnl import", "jrnl export", "jrnl split":
		providertest.Refuses(t, Provider, call, want, dir)
	default:
		call.JSON = true
		if v := registry(t).Decide(Provider.Handlers[call.Path](t.Context(), call)); v != want {
			t.Fatalf("%s: got %+v", call.Path, v)
		}
	}
}

func TestOutputConflictCode(t *testing.T) {
	out := mapError(provider.Call{Printer: testPrinter(t)}, &client.SubjectError{Code: client.CodeOutputConflict, Subject: "x"})
	if v := registry(t).Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
}

// saves acts as jrnl does when it adds newEntry to the private journal beside its config.
const saves = `printf '[2026-01-02 09:00] A\nx\n\n[2026-01-03 09:00] B\n' > "$dir/journal.txt"`

func TestAddKeepsLinkAndMode(t *testing.T) {
	dir, config := diary(t)
	target, link := filepath.Join(dir, "journal.txt"), filepath.Join(dir, "new.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o640); err != nil {
		t.Fatal(err)
	}
	fake(t, answer(oneEntry), answer(oneEntry, newEntry), saves)
	call := provider.Call{Path: "jrnl add", Args: []string{"B"}, Flags: map[string]string{"config": config, "journal": "new", "dry-run": "true"}, JSON: true, Printer: testPrinter(t)}
	if out := handleAdd(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	holds(t, target, oneText)
	delete(call.Flags, "dry-run")
	if out := handleAdd(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	holds(t, target, oneText+"\n[2026-01-03 09:00] B\n")
	if info, err := os.Lstat(link); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("the link is gone: %v", err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed: %v", err)
	}
}

func TestSearchText(t *testing.T) {
	_, config := diary(t)
	fake(t, answer(starred), "", "exit 9")
	var stdout bytes.Buffer
	call := provider.Call{Path: "jrnl search", Flags: map[string]string{"config": config}, Stdout: &stdout, Printer: testPrinter(t)}
	if out := handleSearch(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	if want := "2026-01-02 09:00 A *\n  x\nEntries found: 1 of 1.\n"; stdout.String() != want {
		t.Fatalf("got %q", stdout.String())
	}
}

func TestCancels(t *testing.T) {
	dir, config := diary(t)
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, answer(oneEntry), "", ": > '"+marker+"'; exec /bin/sleep 10")
	printer := testPrinter(t)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}},
			func(ctx context.Context) contract.Outcome {
				return handleAdd(ctx, provider.Call{Path: "jrnl add", Args: []string{"B"}, Flags: map[string]string{"config": config}, JSON: true, Printer: printer})
			})
	}
}

func TestLinkedSplit(t *testing.T) {
	_, cfg := diary(t)
	d := t.TempDir()
	first := write(t, d+"/2026-01-02_a.json", "old")
	second := d + "/2026-01-03_b.json"
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	entries := answer(oneEntry, newEntry)
	fake(t, entries, entries, `printf '%s' '`+oneEntry+`' > "$last/2026-01-02_a.json"
printf '%s' '`+newEntry+`' > "$last/2026-01-03_b.json"`)
	c := provider.Call{Path: "jrnl split", Args: []string{d}, Flags: map[string]string{"config": cfg, "force": "true", "format": "json"}, Printer: testPrinter(t), JSON: true}
	if out := handleSplit(t.Context(), c); len(out.Errors) != 0 {
		t.Fatal(out.Errors)
	}
	holds(t, first, oneEntry)
	holds(t, second, newEntry)
}

func TestExportProbeWriter(t *testing.T) {
	_, config := diary(t)
	d := t.TempDir()
	out := write(t, d+"/out.json", "original")
	entries := answer(oneEntry)
	fake(t, entries, entries, `printf '%s' '`+entries+`' > "$last"`)
	bin := os.Getenv("PATH") + "/jrnl"
	script, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	write(t, bin, strings.Replace(string(script), "for last;", `if [ "$1" = --version ] && [ ! -f "`+d+`/done" ];then echo other > "`+out+`";touchfile="`+d+`/done";: > "$touchfile";fi
for last;`, 1))
	c := provider.Call{Path: "jrnl export", Args: []string{out}, Flags: map[string]string{"config": config, "force": "true", "format": "json"}, Printer: testPrinter(t), JSON: true}
	if v := registry(t).Decide(handleExport(t.Context(), c)); v.Lead != client.CodeOutputConflict {
		t.Errorf("expected conflict: %v", v)
	}
	holds(t, out, "other\n")
}
