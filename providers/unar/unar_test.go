package unar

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

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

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
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func tool(t *testing.T, body string) {
	bin := t.TempDir()
	file := put(t, filepath.Join(bin, "unar"), "#!/bin/sh\nif [ \"$1\" = -version ]; then echo v1.10.7; exit 0; fi\n"+body)
	if err := os.Chmod(file, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	file := put(t, filepath.Join(dir, "x.zip"), "archive")
	c := provider.Call{Path: "unar extract", Args: []string{file, file}, Printer: printer(t)}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	tool(t, "exit 0")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNAR_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = filepath.Join(dir, "out")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNAR_INVALID", Exit: 2}, dir)
}

func TestCancels(t *testing.T) {
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(sig.String(), func(t *testing.T) {
			dir := t.TempDir()
			archive, marker := put(t, filepath.Join(dir, "x.zip"), "archive"), filepath.Join(t.TempDir(), "started")
			tool(t, `: > "`+marker+`"; exec /bin/sleep 60`)
			c := provider.Call{Path: "unar extract", Args: []string{archive, filepath.Join(dir, "new")}, Printer: printer(t)}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
				return Provider.Handlers[c.Path](ctx, c)
			})
		})
	}
}

func TestStaging(t *testing.T) {
	dir := t.TempDir()
	archive := put(t, filepath.Join(dir, "-notes.zip"), "archive")
	out := filepath.Join(dir, "out")
	kept := put(t, filepath.Join(out, "a.txt"), "original")
	tool(t, `printf hello > "$5/a.txt"`)
	c := provider.Call{Path: "unar extract", Args: []string{archive, out}, Printer: printer(t), JSON: true}
	for _, flag := range []string{"dry-run", "rename", "skip", "overwrite"} {
		c.Flags = map[string]string{flag: "true"}
		got := run(t.Context(), c)
		if len(got.Errors) != 0 {
			t.Fatal(got.Errors)
		}
		want := "original"
		if flag == "overwrite" {
			want = "hello"
		}
		if b, err := os.ReadFile(kept); err != nil || string(b) != want {
			t.Fatalf("%s: got %q, %v", flag, b, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(out, "a-1.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("renamed file: got %q, %v", b, err)
	}
}

func TestMalformedEncodings(t *testing.T) {
	tool(t, "echo unexpected")
	c := provider.Call{Path: "unar encodings", Printer: printer(t)}
	if got := registry(t).Decide(run(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
		t.Fatal(got)
	}
}
