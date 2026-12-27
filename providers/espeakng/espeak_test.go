package espeakng

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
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

func newCall(t *testing.T, verb string, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "espeakng " + verb, Args: args, Flags: flags, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "espeak-ng"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'eSpeak NG text-to-speech: 1.52.0'; exit 0; fi\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestSpeech(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	call := newCall(t, "render", map[string]string{}, "hello", filepath.Join(dir, "out.wav"))
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	fake(t, `echo bad > "$2"`)
	if v, _ := run(t, call); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
	if _, err := os.Stat(call.Args[1]); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	call.Args[0] = " "
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	fake(t, "echo drift")
	if v, _ := run(t, newCall(t, "voices", nil)); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
	fake(t, "echo hello")
	if v, d := run(t, newCall(t, "ipa", nil, "hello")); v.Exit != 0 || d["text"] != "hello\n" {
		t.Fatal(v, d)
	}
	fake(t, "exit 7")
	if v, _ := run(t, newCall(t, "ipa", nil, "hello")); v.Lead != contract.Runtime {
		t.Fatal(v)
	}
}

func TestCancel(t *testing.T) {
	dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
	fake(t, `: > '`+marker+`'; exec /bin/sleep 60`)
	call := newCall(t, "render", map[string]string{}, "hello", filepath.Join(dir, "out.wav"))
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
}

func TestProtectedFiles(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fake(t, `echo hello > "${3#--phonout=}"`)
	for _, file := range []string{"en_list", "en_rules"} {
		if err := os.WriteFile(file, []byte("source"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link("en_list", "alias"); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"alias", "en_rules", "missing/../file"} {
		call := newCall(t, "dictionary", map[string]string{"force": "true"}, out)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	if err := os.MkdirAll("physical/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("physical/sub", "link"); err != nil {
		t.Fatal(err)
	}
	call := newCall(t, "save", map[string]string{}, "-word", "link/../-result")
	call.Flags["dry-run"] = "true"
	if v, _ := run(t, call); v.Exit != 0 {
		t.Fatal(v)
	}
	if _, err := os.Stat("physical/-result"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	delete(call.Flags, "dry-run")
	if v, _ := run(t, call); v.Exit != 0 {
		t.Fatal(v)
	}
	if b, err := os.ReadFile("physical/-result"); err != nil || string(b) != "hello\n" {
		t.Fatal(err, string(b))
	}
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fake(t, `echo other > result; echo hello > "${3#--phonout=}"`)
	call := newCall(t, "save", map[string]string{}, "hello", "result")
	if v, _ := run(t, call); v.Lead != contract.ConfirmationRequired {
		t.Fatal(v)
	}
	if b, err := os.ReadFile("result"); err != nil || string(b) != "other\n" {
		t.Fatal(err, string(b))
	}
}

func TestOccupiedPreview(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	fake(t, "exit 9")
	if err := os.WriteFile("existing", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{"save", "render", "split"} {
		call := newCall(t, verb, map[string]string{}, "hello", "existing")
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, dir)
		call.Flags = map[string]string{"force": "true", "dry-run": "true"}
		if v, _ := run(t, call); v.Exit != 0 {
			t.Fatal(verb, v)
		}
	}
	if b, err := os.ReadFile("existing"); err != nil || string(b) != "keep" {
		t.Fatal(string(b), err)
	}
}
