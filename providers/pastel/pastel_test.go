package pastel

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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T, script string) (provider.Call, contract.Registry) {
	t.Helper()
	dir := t.TempDir()
	if script != "" {
		body := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'pastel 0.12.0'; exit 0; fi\n" + script
		if err := os.WriteFile(filepath.Join(dir, "pastel"), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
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
	return provider.Call{Path: "pastel color", Args: []string{"red"}, Printer: bundle.Printer("en")}, m.Registry()
}

func TestFailures(t *testing.T) {
	for _, tc := range []struct {
		name, script, arg string
		code              contract.Code
		exit              contract.ExitCode
	}{
		{"missing", "", "red", contract.PrereqMissing, contract.ExitHuman},
		{"picker", "exit 9", "pick", contract.UsageInvalid, contract.ExitUsage},
		{"stdin", "exit 9", "-", contract.UsageInvalid, contract.ExitUsage},
		{"bad color", "echo \"[pastel error]: Could not parse color 'bad'\" >&2; exit 1", "bad", contract.UsageInvalid, contract.ExitUsage},
		{"unknown", "exit 42", "red", contract.Runtime, contract.ExitRuntime},
		{"malformed", "echo nonsense", "red", contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call, r := setup(t, tc.script)
			call.Args = []string{tc.arg}
			for _, call.JSON = range []bool{false, true} {
				got := r.Decide(Provider.Handlers[call.Path](t.Context(), call))
				if got.Lead != tc.code || got.Exit != tc.exit {
					t.Fatalf("got %+v", got)
				}
			}
		})
	}
}

func TestColor(t *testing.T) {
	call, _ := setup(t, `[ "$*" = "--color-mode off color -- red" ] || exit 1
echo 'hsl(0,100.0%,50.0%)'`)
	var stdout bytes.Buffer
	call.Stdout = &stdout
	got := Provider.Handlers[call.Path](t.Context(), call)
	if stdout.String() != "hsl(0,100.0%,50.0%)\n" || got.Data.(map[string]any)["lines"] != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		sig  syscall.Signal
		want contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		call, r := setup(t, `: > "`+marker+`"
exec /bin/sleep 10`)
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: tc.want}, func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
	}
}
