package timewarrior

import (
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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, script string) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "timew"), []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 1.10.0; exit 0; fi\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	c := provider.Call{Path: "timewarrior delete", Args: []string{"@1"}, Flags: map[string]string{"data": dir}, Printer: testPrinter(t)}
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
	fake(t, "exit 1")
	for _, arg := range []string{"@0", "rc.confirmation=off", ":yes", "@2 @1"} {
		c.Args = []string{arg}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "timewarrior export", Flags: map[string]string{"data": dir}, Printer: testPrinter(t), JSON: true}
	run := func(ctx context.Context) contract.Outcome { return Provider.Handlers[c.Path](ctx, c) }
	for _, script := range []string{"exit 1", "echo null", "echo '['", "echo '[{}]'"} {
		fake(t, script)
		if out := run(t.Context()); len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
			t.Fatalf("%+v", out)
		}
	}
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, `: > "`+marker+`"
exec /bin/sleep 10`)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: []string{dir}}, run)
}

func TestPreparation(t *testing.T) {
	dir := t.TempDir()
	fake(t, `echo '[{"id":1,"start":"20250102T090000Z","end":"20250102T100000Z"}]'`)
	c := provider.Call{Path: "timewarrior export", Flags: map[string]string{"data": dir}, Printer: testPrinter(t), JSON: true}
	invalid := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	check := func(want contract.Verdict) {
		t.Helper()
		if c.Path == "timewarrior export" {
			if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != want.Lead {
				t.Fatalf("export: %+v", out)
			}
			return
		}
		providertest.Refuses(t, Provider, c, want, dir)
	}
	check(invalid)
	if err := os.Mkdir(dir+"/data", 0o700); err != nil {
		t.Fatal(err)
	}
	file := dir + "/broken.json"
	if err := os.WriteFile(file, []byte(`[{"start":"20250102T140000Z"`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", dir + "/absent", file} {
		c.Flags["data"] = path
		check(invalid)
	}
	c.Flags["data"] = dir
	for _, args := range [][]string{
		{"export", "2025-01-01"},
		{"track", "2025-02-01", "2025-01-01"},
		{"modify-range", "@1", "2025-01-02", "2025-01-01"},
		{"start", "2025-13-99", "demo"},
		{"stop", "2025-02-30"},
		{"delete", "@99"},
		{"tag", "@1", "123"},
		{"join", "@1", "@1"},
		{"import", dir},
		{"import", file},
		{"resize", "@1", "0min"},
		{"lengthen", "@1", "0h0min"},
		{"shorten", "@1", "0s"},
	} {
		c.Path = "timewarrior " + args[0]
		c.Args = args[1:]
		check(invalid)
	}
	c.Path = "timewarrior delete"
	c.Args = []string{"@1"}
	if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired || !strings.Contains(out.Errors[0].Message, "delete") {
		t.Fatalf("%+v", out)
	}
	if err := os.WriteFile(dir+"/data/2025-01.data", []byte("inc 20250103T150000Z - 20250\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
}

func TestUpstreamErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/data", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		job, script string
		code        contract.Code
	}{
		{"export", `echo '[{"id":1,"start":"20250102T100000Z","end":"20250102T090000Z"}]'`, contract.Runtime},
		{"export", `echo "ID does not correspond to any tracking" >&2; exit 1`, contract.UsageInvalid},
		{"get", `if [ "$3" = get ]; then echo 1; else echo '[]'; fi`, contract.Runtime},
	} {
		fake(t, tt.script)
		c := provider.Call{Path: "timewarrior " + tt.job, Flags: map[string]string{"data": dir}, Printer: testPrinter(t), JSON: true}
		if out := Provider.Handlers[c.Path](t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != tt.code {
			t.Fatalf("%s: %+v", tt.job, out)
		}
	}
}
