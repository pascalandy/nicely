package visidata

import (
	"bytes"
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

func fixture(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, body string) {
	bin := t.TempDir()
	fixture(t, filepath.Join(bin, "visidata"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'saul.pw/VisiData v3.5.1'; exit 0; fi\n"+body+"\n")
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	fixture(t, "-in", "a,b\nx,y\n")
	fixture(t, "bad", "a,b\nx\n")
	fixture(t, "kept", "keep")
	call := provider.Call{Path: "visidata export", Printer: testPrinter(t), Args: []string{"-in", "out"}}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	fake(t, "exit 1")
	for _, args := range [][]string{{"bad", "out"}, {"-in", "-in"}, {"missing/../-in", "out"}, {"-in", "missing/../out"}} {
		call.Args = args
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
	call.Args = []string{"-in", "kept"}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}, dir)
}

func TestExport(t *testing.T) {
	t.Chdir(t.TempDir())
	fixture(t, "-input", "a,b\nx,y\n")
	var stdout bytes.Buffer
	call := provider.Call{Path: "visidata export", Args: []string{"-input", "out"}, Printer: testPrinter(t), Stdout: &stdout}
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{"exit 9", "printf 'a\\tb\\n'"} {
		fake(t, script)
		if v := m.Registry().Decide(handle(t.Context(), call)); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatal(v)
		}
		if _, err := os.Stat("out"); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	fake(t, readTSV+"printf 'a\\tb\\nx\\ty\\n'")
	if out := handle(t.Context(), call); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	b, err := os.ReadFile("out")
	if err != nil || string(b) != "a\tb\nx\ty\n" || stdout.Len() == 0 {
		t.Fatalf("%q %v %q", b, err, stdout.String())
	}
}

func TestCancel(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input")
	fixture(t, input, "a\nb\n")
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > \""+marker+"\"\nexec /bin/sleep 10")
		call := provider.Call{Path: "visidata sheet", Args: []string{input}, Printer: testPrinter(t), JSON: true}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, call) })
	}
}

func TestPublication(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	fixture(t, "real/input", "a,b\nx,y\n")
	fixture(t, "input", "different")
	call := provider.Call{Path: "visidata export", Args: []string{"link/../input", "link/../out"}, Printer: testPrinter(t), JSON: true}
	fake(t, readTSV+"printf 'a\\tb\\nx\\ty\\n'")
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	call.Flags = map[string]string{"dry-run": "true"}
	if out := handle(t.Context(), call); len(out.Errors) > 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat("real/out"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	call.Flags = nil
	if out := handle(t.Context(), call); len(out.Errors) > 0 {
		t.Fatal(out)
	}
	info, err := os.Stat("real/out")
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info, err)
	}
	call.Args[1] = "race"
	fake(t, readTSV+"printf other > race\nprintf 'a\\tb\\nx\\ty\\n'")
	out := handle(t.Context(), call)
	b, err := os.ReadFile("race")
	if err != nil || string(b) != "other" || len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatal(out, err, string(b))
	}
}

const readTSV = `case "$*" in *"-of jsonla"*) echo '["a","b"]'; echo '["x","y"]'; exit 0;; esac
`
