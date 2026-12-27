package organize

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, script string) (provider.Call, contract.Registry, string) {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	bin := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write("rules.yaml", "rules: [{locations: [.], actions: [{rename: new.txt}]}]")
	write(filepath.Join(bin, "organize"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'organize v3.4.0'; exit 0; fi\n"+script+"\n")
	t.Setenv("PATH", bin)
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "organize run", Args: []string{"rules.yaml", "."}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true, Mode: contract.NonInteractive}, m.Registry(), dir
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "marker")
		call, registry, dir := setup(t, `: > "$MARKER"; exec /bin/sleep 60`)
		t.Setenv("MARKER", marker)
		providertest.Cancels(t, registry, providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
	}
}

func TestRefusal(t *testing.T) {
	call, _, dir := setup(t, "exit 1")
	for _, action := range []string{"delete", "trash", "{shell: false}", "{python: false}", "{rename: {name: a, on_conflict: overwrite}}", "{rename: '../escape'}", "{rename: '{name}.txt'}"} {
		if err := os.WriteFile("rules.yaml", []byte("rules: [{locations: [.], actions: ["+action+"]}]"), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}

func TestMissing(t *testing.T) {
	call, _, dir := setup(t, "exit 1")
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestReport(t *testing.T) {
	for _, script := range []string{"exit 1", "echo truncated"} {
		call, _, dir := setup(t, script)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
}

func TestInputRefusals(t *testing.T) {
	c, _, dir := setup(t, "exit 9")
	want := contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}
	for _, folder := range []string{"missing", "rules.yaml"} {
		c.Args[1] = folder
		providertest.Refuses(t, Provider, c, want, dir)
	}
	c.Args[1] = "."
	for _, tags := range []string{"-blue", "red,*", "bad!"} {
		c.Flags["tags"] = tags
		providertest.Refuses(t, Provider, c, want, dir)
	}
	delete(c.Flags, "tags")
	for _, s := range []string{
		"rules: [", "rules: []", "rules: []\n---\nrules: []",
		"rules: [{locations: [.], actions: [{rename: x}]}]\n---\nother: yes",
		"rules: [{locations: [.], actions: [{rename: x}], unknown: 3}]",
		"rules: [{locations: [/tmp], actions: [{rename: x}]}]",
		"rules: [{locations: [..], actions: [{rename: x}]}]",
		"rules: [{locations: [.], filters: [{name: foo}], actions: [{rename: x}]}]",
		"rules: [{locations: [.], actions: [{rename: a/b}]}]",
		"rules: [{locations: [.], actions: [{move: .}]}]",
		"rules: [{locations: [.], actions: [{copy: dest/}]}]",
		"rules: [{locations: [.], actions: [{copy: x.txt}, {move: b.txt}]}]",
	} {
		if err := os.WriteFile("rules.yaml", []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}
}

func TestSingular(t *testing.T) {
	c, _, _ := setup(t, "echo 'No problems found in rules.yaml'")
	c.Path = "organize check"
	c.Args = c.Args[:1]
	c.JSON = false
	var buf bytes.Buffer
	c.Stdout = &buf
	if out := handle(t.Context(), c); len(out.Errors) != 0 || !strings.HasPrefix(buf.String(), "1 result\n") {
		t.Fatalf("%+v %q", out, buf.String())
	}
}
