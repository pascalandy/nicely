package detox

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/detox/client"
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
	write(filepath.Join(bin, "detox"), "#!/bin/sh\nif [ \"$1\" = -V ]; then echo 'detox 3.0.1'; exit 0; fi\n"+script+"\n")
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
	return provider.Call{Path: "detox rename", Args: []string{"A B"}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true, Mode: contract.NonInteractive}, m.Registry(), dir
}

func TestRefusals(t *testing.T) {
	call, _, dir := setup(t, "echo 'A B -> A_B'")
	if err := os.WriteFile("A_B", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	refuses := func(code contract.Code) {
		t.Helper()
		providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, dir)
	}
	refuses(client.Occupied)
	call.Args = []string{"missing/../A B"}
	refuses(contract.UsageInvalid)
	call.Args = []string{"A B"}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}

func TestFaults(t *testing.T) {
	for _, script := range []string{"echo unexpected >&2; exit 3", "echo 'A B -> ../other'", "printf 'A B -> short'", "echo 'A B -> /etc/name'", "echo drift"} {
		t.Run(script, func(t *testing.T) {
			call, _, dir := setup(t, script)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
		})
	}
}

func TestMove(t *testing.T) {
	for _, path := range []string{"-a b", "link/../A B"} {
		t.Run(path, func(t *testing.T) {
			call, _, _ := setup(t, `case "$2" in
 "./-a b") echo './-a b -> ./a_b';;
 "link/../A B") echo 'link/../A B -> link/../a_b';;
 *) exit 1;;
esac`)
			if err := os.MkdirAll("d/sub", 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("d/sub", "link"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
				t.Fatal(err)
			}
			call.Args = []string{path}
			call.JSON = false
			var out bytes.Buffer
			call.Stdout = &out
			dir, _ := filepath.Split(path)
			for _, dry := range []string{"true", "false"} {
				call.Flags["dry-run"] = dry
				result := handle(t.Context(), call)
				if len(result.Errors) > 0 || !bytes.Contains(out.Bytes(), []byte("a_b")) {
					t.Fatalf("%+v %s", result, out.String())
				}
				want := path
				if dry == "false" {
					want = dir + "a_b"
				}
				if data, err := os.ReadFile(want); err != nil || string(data) != "data" {
					t.Fatalf("%s %v", data, err)
				}
				out.Reset()
			}
		})
	}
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

func TestDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		script string
		code   contract.Code
	}{
		{"echo 'Cannot rename A B to A_B: file already exists' >&2", client.Occupied},
		{"echo 'detox: no sequence to work with' >&2; exit 1", contract.UsageInvalid},
	} {
		t.Run(string(tc.code), func(t *testing.T) {
			call, _, dir := setup(t, tc.script)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}
