package yq

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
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

// fakeYQ puts a yq on PATH that answers the version probe. It prints results for the call that asks
// for the results as YAML, and runs body for each other call.
func fakeYQ(t *testing.T, results, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'yq version v4.54.1'; exit 0; fi\n" +
		"case \"$*\" in *'-0 -r=false'*) printf '" + results + "'; exit 0;; esac\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "yq"), []byte(script), 0o700); err != nil {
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

func call(t *testing.T, path string, args []string, flags map[string]string) provider.Call {
	t.Helper()
	return provider.Call{Path: "yq " + path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)}
}

func decide(t *testing.T, c provider.Call) (contract.Outcome, contract.Verdict) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	return out, registry(t).Decide(out)
}

func fail1(message string) string { return "echo \"" + message + "\" >&2; exit 1" }

const (
	one    = `a: 1\0`
	good   = `printf 'a: 1\n'`
	asJSON = `printf '{"a": 1}\n'`
)

var force = map[string]string{"force": "true"}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	in, out := put(t, dir, "in.yaml", "a: 1\n"), filepath.Join(dir, "out.yaml")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for path, args := range map[string][]string{
		"transform": {".", in, out}, "text": {".", in, out}, "front-matter transform": {".", in, out},
		"build": {".", out}, "edit": {".", in}, "combine": {".", out, in}, "split": {".", in, dir},
	} {
		providertest.Refuses(t, Provider, provider.Call{Path: "yq " + path, Args: args, Printer: testPrinter(t)}, want, dir)
	}
	for _, path := range []string{"query", "check", "inspect", "front-matter query"} {
		if _, got := decide(t, call(t, path, []string{".", in}, nil)); got != want {
			t.Errorf("%s: got %+v", path, got)
		}
	}
}

// TestOutputConflict changes the destination while the authorized run works.
func TestOutputConflict(t *testing.T) {
	for _, command := range []string{"edit", "transform"} {
		t.Run(command, func(t *testing.T) {
			dir := t.TempDir()
			in, out := put(t, dir, "in.yaml", "a: 1\n"), put(t, dir, "out.yaml", "old: 1\n")
			args, target := []string{".", in, out}, out
			if command == "edit" {
				args, target = args[:2], in
			}
			fakeYQ(t, one, "echo 'other: writer' > '"+target+"'; "+good)
			got, verdict := decide(t, call(t, command, args, force))
			if verdict != (contract.Verdict{Lead: client.CodeOutputConflict, Exit: contract.ExitRuntime}) {
				t.Fatalf("got %+v: %+v", verdict, got.Errors)
			}
			if text, err := os.ReadFile(target); err != nil || string(text) != "other: writer\n" {
				t.Fatalf("destination changed: %q, %v", text, err)
			}
		})
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	fakeYQ(t, one, good)
	in := put(t, t.TempDir(), "in.yaml", "a: 1\n")
	if err := os.Chmod(in, 0); err != nil {
		t.Fatal(err)
	}
	if _, got := decide(t, call(t, "query", []string{".", in}, nil)); got != (contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}) {
		t.Fatalf("got %+v", got)
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(signal.String(), func(t *testing.T) {
			dir := t.TempDir()
			in := put(t, dir, "in.yaml", "a: 1\n")
			marker := filepath.Join(t.TempDir(), "started")
			fakeYQ(t, one, ": > '"+marker+"'\nexec /bin/sleep 10")
			c := call(t, "edit", []string{".", in}, force)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[c.Path](ctx, c)
			})
		})
	}
}
