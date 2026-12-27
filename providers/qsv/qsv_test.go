package qsv

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/qsv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// The manifest and the catalog are large, so the tests read each one once.
var (
	readPrinter = sync.OnceValues(func() (*i18n.Printer, error) {
		sub, err := fs.Sub(locales, "locales")
		if err != nil {
			return nil, err
		}
		bundle, err := i18n.Load(i18n.Locales(), sub)
		if err != nil {
			return nil, err
		}
		return bundle.Printer("en"), nil
	})
	readRegistry = sync.OnceValues(func() (contract.Registry, error) {
		m, err := contract.ParseManifest(manifest, "")
		return m.Registry(), err
	})
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	p, err := readPrinter()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	r, err := readRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// fakeQSV puts a qsv on PATH that answers the version probe, then runs body. $OUT is the output file of the call.
func fakeQSV(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = --version ]; then echo qsv 30.0.0-test; exit 0; fi
for a in "$@"; do case "$a" in --output=*) OUT=${a#--output=};; esac; done
` + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "qsv"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func put(t *testing.T, dir, name, text string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, path string, args []string, flags map[string]string) contract.Outcome {
	t.Helper()
	return Provider.Handlers["qsv "+path](t.Context(), provider.Call{Path: "qsv " + path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)})
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

const good = `printf 'a\n1\n' > "$OUT"`

func says(exit, text string) string { return "echo '" + text + "' >&2; exit " + exit }

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	in := put(t, dir, "in", "a\n")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	call := provider.Call{Path: "qsv sort", Args: []string{in, filepath.Join(dir, "out")}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, want, dir)
	for path, args := range map[string][]string{"stats": {in}, "geocache info": nil, "validate csv": {in}} {
		if got := registry(t).Decide(run(t, path, args, nil)); got != want {
			t.Errorf("%s: got %+v", path, got)
		}
	}
}

// TestOutputConflict replaces the destination while the authorized run works.
func TestOutputConflict(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, dir, "in", "a\n1\n"), put(t, dir, "out", "old\n")
	other := put(t, dir, "other", "other writer\n")
	fakeQSV(t, good+"; /bin/mv '"+other+"' '"+out+"'")
	got := run(t, "sort", []string{in, out}, map[string]string{"force": "true"})
	if v := registry(t).Decide(got); v != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
		t.Fatalf("got %+v", v)
	}
	if text, err := os.ReadFile(out); err != nil || string(text) != "other writer\n" {
		t.Fatalf("destination changed: %q, %v", text, err)
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	fakeQSV(t, good)
	in := put(t, t.TempDir(), "in", "a\n")
	if err := os.Chmod(in, 0); err != nil {
		t.Fatal(err)
	}
	if v := registry(t).Decide(run(t, "stats", []string{in}, nil)); v != (contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}) {
		t.Fatalf("got %+v", v)
	}
}

func TestNoteOfQSV(t *testing.T) {
	fakeQSV(t, good+"; echo 'warning: 2 rows skipped' >&2")
	dir := t.TempDir()
	out := run(t, "sort", []string{put(t, dir, "in", "a\n1\n"), filepath.Join(dir, "out")}, nil)
	if len(out.Errors) != 0 || len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodeNote {
		t.Fatalf("got %+v", out)
	}
}

func TestHumanText(t *testing.T) {
	dir := t.TempDir()
	in := put(t, dir, "in", "a\n1\n")
	for _, tc := range []struct {
		name, fake, path string
		args             []string
		flags            map[string]string
		want             string
	}{
		{"rows", `printf 'a\n\033[31m\n'`, "stats", []string{in}, nil, "a\n\\x1b[31m\n"},
		{"written", good, "sort", []string{in, filepath.Join(dir, "new")}, nil, "Wrote "},
		{"dry run", good, "sort", []string{in, filepath.Join(dir, "dry")}, map[string]string{"dry-run": "true"}, "Nothing was changed."},
		{"fact", "exit 1", "sortcheck", []string{in}, nil, ""},
		{"valid", "exit 0", "snappy check", []string{in}, nil, "Done: valid=true."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeQSV(t, tc.fake)
			var stdout bytes.Buffer
			Provider.Handlers["qsv "+tc.path](t.Context(), provider.Call{Path: "qsv " + tc.path, Args: tc.args, Flags: tc.flags, Stdout: &stdout, Printer: testPrinter(t)})
			if !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("stdout %q", stdout.String())
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(signal.String(), func(t *testing.T) {
			dir := t.TempDir()
			in, key := put(t, dir, "in", "a\n"), put(t, dir, "key", "k")
			out := put(t, dir, "out", "old\n")
			for command, args := range map[string][]string{"sort": {in, out}, "blake3 hash": {out, in}} {
				marker := filepath.Join(t.TempDir(), "started")
				fakeQSV(t, ": > '"+marker+"'\nexec /bin/sleep 10")
				flags := map[string]string{"force": "true"}
				if command != "sort" {
					flags["key-file"] = key
				}
				providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
					return Provider.Handlers["qsv "+command](ctx, provider.Call{Path: "qsv " + command, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)})
				})
			}
		})
	}
}

func TestSkillWarnsAboutSQLPTypeInference(t *testing.T) {
	guide, err := fs.ReadFile(Provider.Skill, "skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	for paragraph := range strings.SplitSeq(string(guide), "\n\n") {
		if strings.Contains(paragraph, "before `SELECT`") {
			for _, term := range []string{"`sqlp`", "`sqlp export`", "identifiers", "`007`", "`7.0`", "`1e3`", "`1000.0`"} {
				if !strings.Contains(paragraph, term) {
					t.Errorf("SQL type inference warning lacks %q", term)
				}
			}
			return
		}
	}
	t.Fatal("qsv guide lacks a warning about type inference before SELECT")
}
