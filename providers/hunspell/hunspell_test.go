package hunspell

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/hunspell/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	versionLine = "@(#) International Ispell Version 3.2.06 (but really Hunspell 1.7.6)"
	loaded      = `printf 'SEARCH PATH:\n.::/none\nAVAILABLE DICTIONARIES (path):\n./toy\nLOADED DICTIONARY:\n./toy.aff\n./toy.dic\n' >&2`
	absent      = `printf 'SEARCH PATH:\n.::/none\nAVAILABLE DICTIONARIES (path):\n' >&2; echo "Can't open affix or dictionary files for dictionary named x." >&2; exit 1`
)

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

// fake installs a hunspell that answers the version, the dictionary list, and one mode.
// The mode script finds the staged file in $file.
func fake(t *testing.T, version, list, mode string) {
	t.Helper()
	script := "#!/bin/sh\nfor file; do :; done\ncase \" $* \" in\n*' --version '*) echo '" + version + "' ;;\n*' -D '*) " + list + " ;;\n*) " + mode + " ;;\nesac\n"
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "hunspell"), []byte(script), 0o700); err != nil {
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

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	dir := t.TempDir()
	locked := write(t, filepath.Join(dir, "locked.txt"), "hello\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	fake(t, versionLine, loaded, "exit 9")
	out := handleCheck(t.Context(), provider.Call{Path: "hunspell check", Args: []string{locked}, JSON: true, Printer: testPrinter(t)})
	if v := registry(t).Decide(out); v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
		t.Fatalf("got %+v", v)
	}
}

func TestPrerequisite(t *testing.T) {
	dir := t.TempDir()
	text := write(t, filepath.Join(dir, "notes.txt"), "hello\n")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	calls := map[string][]string{
		"hunspell fix": {text, filepath.Join(dir, "out.txt")}, "hunspell learn": {filepath.Join(dir, "p"), "word"},
		"hunspell suffixes": {"walk"}, "hunspell dictionaries": nil,
	}
	check := func(t *testing.T) {
		for path, handler := range Provider.Handlers {
			args, special := calls[path]
			if !special {
				args = []string{text}
			}
			call := provider.Call{Path: path, Args: args, Printer: testPrinter(t)}
			if path == "hunspell fix" || path == "hunspell learn" {
				providertest.Refuses(t, Provider, call, want, dir)
				continue
			}
			call.JSON = true
			if v := registry(t).Decide(handler(t.Context(), call)); v != want {
				t.Fatalf("%s: got %+v", path, v)
			}
		}
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	// The SDK probe reads 3.2.06 here, so only the client can refuse this release.
	t.Run("older release", func(t *testing.T) {
		fake(t, strings.Replace(versionLine, "1.7.6", "1.7.2", 1), loaded, "exit 9")
		check(t)
	})
}

func TestOutputConflictCode(t *testing.T) {
	out := mapError(provider.Call{Printer: testPrinter(t)}, &client.SubjectError{Code: client.CodeOutputConflict, Subject: "x"})
	if v := registry(t).Decide(out); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Fatalf("got %+v", v)
	}
}

func TestCheckText(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "-notes.txt", "hello wrld\n")
	fake(t, versionLine, loaded, "printf '%s\\n' '"+versionLine+"' '*' '& wrld 1 7: world' ''; echo 'error - iconv: UTF-8 -> X' >&2")
	var stdout bytes.Buffer
	out := handleCheck(t.Context(), provider.Call{Path: "hunspell check", Args: []string{"-notes.txt"}, Stdout: &stdout, Printer: testPrinter(t)})
	if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Line 1: wrld -> world") {
		t.Fatalf("%+v %q", out, stdout.String())
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Code != client.CodeUnsupportedCharacters {
		t.Fatalf("warnings: %+v", out.Warnings)
	}
}

func TestCancels(t *testing.T) {
	dir := t.TempDir()
	text := write(t, filepath.Join(dir, "notes.txt"), "hello wrld\n")
	marker := filepath.Join(dir, "started")
	fake(t, versionLine, loaded, ": > '"+marker+"'; exec /bin/sleep 10")
	printer := testPrinter(t)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(marker)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{text}},
			func(ctx context.Context) contract.Outcome {
				return handleFix(ctx, provider.Call{Path: "hunspell fix", Args: []string{text, filepath.Join(dir, "out")}, JSON: true, Printer: printer})
			})
	}
}
