package jq

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/jq/client"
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

// fakeJQ puts a jq on PATH that answers the version probe, then runs body.
func fakeJQ(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo jq-1.8.2; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "jq"), []byte(script), 0o700); err != nil {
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

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

// TestRefusals checks that a run and its dry run give one verdict and change no file.
func TestRefusals(t *testing.T) {
	const quiet, output = "exit 0", "echo 1"
	for _, tc := range []struct {
		name, fake, command string
		args                []string
		flags               map[string]string
		lists               map[string][]string
		code                contract.Code
	}{
		{"missing input", output, "transform", []string{".", "nope", "out"}, nil, nil, client.CodeFileNotFound},
		{"folder input", output, "transform", []string{".", "sub", "out"}, nil, nil, contract.UsageInvalid},
		{"not UTF-8", output, "transform", []string{".", "latin", "out"}, nil, nil, client.CodeInvalidInput},
		{"parse error", `echo "jq: parse error: Unfinished JSON term" >&2; exit 5`, "transform", []string{".", "in", "out"}, nil, nil, client.CodeInvalidInput},
		{"compile error", `echo "jq: 1 compile error" >&2; exit 3`, "transform", []string{".[", "in", "out"}, nil, nil, client.CodeInvalidFilter},
		{"filter error", `echo "jq: error (at in:1): Cannot index" >&2; exit 5`, "text", []string{".a", "in", "out"}, nil, nil, client.CodeFilterFailed},
		{"silent filter error", "exit 5", "text", []string{"null | halt_error", "in", "out"}, nil, nil, client.CodeFilterFailed},
		{"no output", quiet, "transform", []string{"empty", "in", "out"}, nil, nil, client.CodeEmptyOutput},
		{"occupied", output, "transform", []string{".", "in", "kept"}, nil, nil, contract.ConfirmationRequired},
		{"occupied build", output, "build", []string{"1", "kept"}, nil, nil, contract.ConfirmationRequired},
		{"output is input", output, "transform", []string{".", "in", "in"}, map[string]string{"force": "true"}, nil, contract.UsageInvalid},
		{"output is a link to input", output, "transform", []string{".", "in", "alias"}, map[string]string{"force": "true"}, nil, contract.UsageInvalid},
		{"output is a variable file", output, "transform", []string{".", "in", "kept"}, map[string]string{"force": "true"}, map[string][]string{"json-file": {"x=kept"}}, contract.UsageInvalid},
		{"no output folder", output, "transform", []string{".", "in", "nope/out"}, nil, nil, contract.UsageInvalid},
		{"indent zero", output, "transform", []string{".", "in", "out"}, map[string]string{"indent": "0"}, nil, contract.UsageInvalid},
		{"indent eight", output, "transform", []string{".", "in", "out"}, map[string]string{"indent": "8"}, nil, contract.UsageInvalid},
		{"variable without a value", output, "build", []string{"1", "out"}, nil, map[string][]string{"arg": {"x"}}, contract.UsageInvalid},
		{"variable name", output, "build", []string{"1", "out"}, nil, map[string][]string{"arg": {"1x=a"}}, contract.UsageInvalid},
		{"repeated variable", output, "build", []string{"1", "out"}, nil, map[string][]string{"arg": {"x=a"}, "json-arg": {"x=1"}}, contract.UsageInvalid},
		{"variable JSON", output, "build", []string{"1", "out"}, nil, map[string][]string{"json-arg": {"x={"}}, contract.UsageInvalid},
		{"damaged variable file", `echo "jq: Bad JSON in --slurpfile x bad: Unfinished" >&2; exit 2`, "transform", []string{".", "in", "out"}, nil, map[string][]string{"json-file": {"x=bad"}}, client.CodeInvalidInput},
		{"damaged record", `printf '\0361\n'`, "seq", []string{".", "badseq", "out"}, nil, nil, client.CodeInvalidInput},
		{"plain JSON as a sequence", `printf '\0361\n'`, "seq", []string{".", "in", "out"}, nil, nil, client.CodeInvalidInput},
		{"dropped record", `printf '\0361\n'; echo "jq: ignoring parse error: x" >&2`, "seq", []string{".", "goodseq", "out"}, nil, nil, client.CodeInvalidInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeJQ(t, tc.fake)
			dir := t.TempDir()
			put(t, dir, "in", "{\"a\":1}\n")
			put(t, dir, "bad", "{")
			put(t, dir, "kept", "[1]\n")
			put(t, dir, "latin", "\"\xe9\"\n")
			put(t, dir, "goodseq", "\x1e1\n")
			put(t, dir, "badseq", "\x1e1\n\x1e{\"a\":\n\x1e3\n")
			if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("in", filepath.Join(dir, "alias")); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			call := provider.Call{Path: "jq " + tc.command, Args: tc.args, Flags: tc.flags, Lists: tc.lists, Printer: testPrinter(t)}
			exit := contract.ExitUsage
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: exit}, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	in := put(t, dir, "in", "1\n")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	call := provider.Call{Path: "jq transform", Args: []string{".", in, filepath.Join(dir, "out")}, Printer: testPrinter(t)}
	providertest.Refuses(t, Provider, call, want, dir)
	for path, args := range map[string][]string{"jq query": {".", in}, "jq check": {".", in}, "jq test": {in}} {
		out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: args, JSON: true, Printer: testPrinter(t)})
		if got := registry(t).Decide(out); got != want {
			t.Errorf("%s: got %+v", path, got)
		}
	}
}

// TestOutputConflict replaces the destination while the authorized run works.
func TestOutputConflict(t *testing.T) {
	dir := t.TempDir()
	in, out := put(t, dir, "in", "1\n"), put(t, dir, "out", "old\n")
	other := put(t, dir, "other", "other writer\n")
	fakeJQ(t, "/bin/mv '"+other+"' '"+out+"'; echo 1")
	got := Provider.Handlers["jq transform"](t.Context(), provider.Call{
		Path: "jq transform", Args: []string{".", in, out}, Flags: map[string]string{"force": "true"}, JSON: true, Printer: testPrinter(t),
	})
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
	fakeJQ(t, "echo 1")
	dir := t.TempDir()
	in := put(t, dir, "in", "1\n")
	if err := os.Chmod(in, 0); err != nil {
		t.Fatal(err)
	}
	out := Provider.Handlers["jq query"](t.Context(), provider.Call{Path: "jq query", Args: []string{".", in}, JSON: true, Printer: testPrinter(t)})
	if v := registry(t).Decide(out); v != (contract.Verdict{Lead: client.CodePermissionDenied, Exit: contract.ExitUsage}) {
		t.Fatalf("got %+v", v)
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(signal.String(), func(t *testing.T) {
			dir := t.TempDir()
			in, out := put(t, dir, "in", "1\n"), put(t, dir, "out", "old\n")
			marker := filepath.Join(t.TempDir(), "started")
			fakeJQ(t, ": > '"+marker+"'\nexec /bin/sleep 10")
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers["jq transform"](ctx, provider.Call{Path: "jq transform", Args: []string{".", in, out}, Flags: map[string]string{"force": "true"}, JSON: true, Printer: testPrinter(t)})
			})
		})
	}
}
