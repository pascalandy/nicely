package libreoffice

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/providertest"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func printer(t *testing.T) *i18n.Printer {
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
	m, err := contract.ParseManifest(Provider.Manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "note.txt")
	out := filepath.Join(dir, "note.pdf")
	if err := os.WriteFile(in, []byte("Orchard"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "libreoffice convert", Args: []string{in, out}, JSON: true, Printer: printer(t)}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	c.Flags = nil
	c.Args[1] = in
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	c.Args[1] = out
	marker := filepath.Join(t.TempDir(), "started")
	for name, v := range map[string]string{"soffice": "26.8.3.1", "basename": "9.12", "dirname": "9.12", "ls": "9.12", "uname": "9.12", "grep": "3.12-modified", "sed": "4.10"} {
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo " + v + "; exit 0; fi\n: > '" + marker + "'\nexec /bin/sleep 10\n"
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}

func TestOfficeCalls(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "note.txt"), filepath.Join(dir, "new.pdf")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(in, "Orchard")
	c := provider.Call{Path: "libreoffice convert", Args: []string{in, out}, JSON: true, Printer: printer(t)}
	invalid := contract.Verdict{Lead: "LIBREOFFICE_INVALID_INPUT", Exit: 2}
	for _, ext := range []string{"docx", "xlsx", "pptx", "odt", "ods", "odp", "epub", "DOCX"} {
		c.Args[0] = filepath.Join(dir, "fake."+ext)
		write(c.Args[0], "just text")
		providertest.Refuses(t, Provider, c, invalid, dir)
	}
	c.Args = []string{in, filepath.Join(dir, "old.pdf")}
	write(c.Args[1], "old")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "LIBREOFFICE_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = out
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for name, v := range map[string]string{"basename": "9.12", "dirname": "9.12", "ls": "9.12", "uname": "9.12", "grep": "3.12-modified", "sed": "4.10"} {
		write(filepath.Join(bin, name), "#!/bin/sh\necho "+v+"\n")
	}
	fake := func(body string) {
		write(filepath.Join(bin, "soffice"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 26.8.3.1; exit 0; fi\n"+body+"\n")
	}
	absent := func() {
		t.Helper()
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatalf("unexpected publication: %v", err)
		}
	}
	fake("exit 9")
	c.Flags = map[string]string{"dry-run": "true"}
	preview := handle(t.Context(), c)
	data, ok := preview.Data.(map[string]any)
	if !ok || data["dry_run"] != true || len(data["pending_checks"].([]provider.PendingCheck)) == 0 {
		t.Fatalf("%+v", preview)
	}
	absent()
	c.Flags = nil
	for _, tc := range []struct {
		body string
		want contract.Verdict
	}{
		{"echo 'Error: source file could not be loaded' >&2; exit 1", invalid},
		{"echo unknown >&2; exit 9", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
		{"echo garbage > \"$6/note.pdf\"", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
		{"printf '%%PDF-1.7\\n%%%%EOF\\njunk' > \"$6/note.pdf\"", contract.Verdict{Lead: contract.Runtime, Exit: 1}},
	} {
		fake(tc.body)
		got := handle(t.Context(), c)
		if len(got.Errors) != 1 || got.Errors[0].Code != tc.want.Lead {
			t.Fatalf("%s: %+v", tc.body, got)
		}
		if exit, ok := registry(t).Exit(got.Errors[0].Code); !ok || exit != tc.want.Exit {
			t.Fatal(exit)
		}
		absent()
	}
	fake(`case "$3" in
 --cat) printf '\357\273\277Orchard\n';;
 --script-cat) printf "Libraries: 1\nLibrary: 'Standard' children: 1\n\n[Sample]\nREM Orchard\n[/Sample]\n\n";;
 *) exit 9;;
 esac`)
	c.Args = []string{in}
	for job, want := range map[string]string{"text": "\ufeffOrchard\n", "scripts": "Libraries: 1\nLibrary: 'Standard' children: 1\n\n[Sample]\nREM Orchard\n[/Sample]\n\n"} {
		c.Path = "libreoffice " + job
		got := handle(t.Context(), c)
		data, ok := got.Data.(map[string]any)
		if !ok || data["text"] != want || data["bytes_read"] != len(want) {
			t.Fatalf("%s: %+v", job, got)
		}
	}
}
