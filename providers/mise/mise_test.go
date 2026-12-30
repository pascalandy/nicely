package mise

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

func installFakeMise(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "mise")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return path
}

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestAbsent(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, provider.Call{Path: "mise format", Printer: testPrinter(t)}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
}

const fakeProbe = `if [ "$1" = --version ]; then echo "mise 2026.12.16"; exit 0; fi
`

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[os.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		installFakeMise(t, fakeProbe+`: > "`+marker+`"; exec /bin/sleep 60`)
		c := provider.Call{Path: "mise version", Printer: testPrinter(t), JSON: true}
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[c.Path](ctx, c) })
	}
}

func TestRefusals(t *testing.T) {
	installFakeMise(t, fakeProbe+"exit 1")
	dir := t.TempDir()
	input := filepath.Join(dir, "mise.toml")
	if err := os.WriteFile(input, []byte("[tasks]"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		task, out string
		code      contract.Code
	}{
		{"--help", "out", "MISE_INVALID_INPUT"}, {"greet", "mise.toml", contract.ConfirmationRequired},
	} {
		c := provider.Call{Path: "mise run", Args: []string{input, tc.task, filepath.Join(dir, tc.out)}, Printer: testPrinter(t)}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		if tc.code == contract.ConfirmationRequired {
			c.Flags = map[string]string{"force": "true"}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "MISE_OCCUPIED", Exit: contract.ExitUsage}, dir)
		}
	}
}

func TestMalformedAndUnknownFailure(t *testing.T) {
	for _, script := range []string{"echo '{}'", "echo unexpected >&2; exit 1"} {
		installFakeMise(t, fakeProbe+script)
		c := provider.Call{Path: "mise version", Printer: testPrinter(t)}
		if v := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); v.Lead != contract.Runtime {
			t.Fatal(v)
		}
	}
}

func TestValidationDiagnostics(t *testing.T) {
	const report = `{"tasks_validated":1,"errors":2,"warnings":0}`
	for _, tc := range []struct {
		name, script string
		success      bool
	}{
		{"diagnostics", "echo '" + report + "'; exit 1", true},
		{"unexpected exit", "echo '" + report + "'; exit 2", false},
		{"missing counts", "echo '{}'; exit 1", false},
		{"no errors", `echo '{"tasks_validated":1,"errors":0,"warnings":1}'; exit 1`, false},
		{"malformed", "echo invalid; exit 1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFakeMise(t, fakeProbe+tc.script)
			dir := t.TempDir()
			in, out := filepath.Join(dir, "project.toml"), filepath.Join(dir, "result")
			if err := os.WriteFile(in, []byte("[tasks]"), 0o600); err != nil {
				t.Fatal(err)
			}
			c := provider.Call{Path: "mise tasks validate", Args: []string{in, out}, Printer: testPrinter(t), Flags: map[string]string{"force": "true"}, JSON: true}
			result := Provider.Handlers[c.Path](t.Context(), c)
			v := registry(t).Decide(result)
			data, err := os.ReadFile(out)
			if tc.success {
				if v.Exit != 0 || err != nil || string(data) != `{"errors":2,"tasks_validated":1,"warnings":0}` {
					t.Fatalf("%+v, %q, %v", result, data, err)
				}
			} else if v.Lead != contract.Runtime || v.Exit != 1 || !os.IsNotExist(err) {
				t.Fatalf("%+v, %v", result, err)
			}
		})
	}
}
