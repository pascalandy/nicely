package f2

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/f2/client"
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
	write("A B", "alpha\n")
	write(filepath.Join(bin, "f2"), "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'f2 2.3.1'; exit 0; fi\n"+script+"\n")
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
	return provider.Call{Path: "f2 rename", Args: []string{".", " ", "_"}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true, Mode: contract.NonInteractive}, m.Registry(), dir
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

const plan = `echo '[{"status":"ok","source":"A B","target":"A_B","base_dir":".","target_dir":".","is_dir":false}]'`

func TestRefusals(t *testing.T) {
	call, _, dir := setup(t, plan)
	if err := os.WriteFile("A_B", []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.Occupied, Exit: 2}, dir)
	for _, name := range []string{"missing/..", "link/.."} {
		call.Args[0] = name
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
	call.Args[0] = "."
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestFaults(t *testing.T) {
	for _, script := range []string{"echo '['", "echo unexpected >&2; exit 3", "echo '[]'"} {
		call, _, dir := setup(t, script)
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
}

func TestRename(t *testing.T) {
	call, _, _ := setup(t, plan)
	alias := filepath.Join(t.TempDir(), "outside")
	if err := os.Link("A B", alias); err != nil {
		t.Fatal(err)
	}
	call.JSON = false
	var out bytes.Buffer
	call.Stdout = &out
	for _, dry := range []string{"true", "false"} {
		call.Flags["dry-run"] = dry
		result := handle(t.Context(), call)
		if len(result.Errors) > 0 || !bytes.Contains(out.Bytes(), []byte("A_B")) {
			t.Fatalf("%+v %s", result, out.String())
		}
	}
	a, _ := os.Stat(alias)
	b, _ := os.Stat("A_B")
	if !os.SameFile(a, b) {
		t.Fatal("split hard link")
	}
}
