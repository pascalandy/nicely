package tmsu

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

//go:embed live.json
var livePlan []byte

func writeDatabase(t *testing.T) {
	t.Helper()
	var plan struct{ Fixtures map[string][]byte }
	if err := json.Unmarshal(livePlan, &plan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".tmsu/db", plan.Fixtures[".tmsu/db"], 0o600); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, script string) provider.Call {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	if err := os.WriteFile("tmsu", []byte("#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'TMSU 0.7.5'; exit 0; fi\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "tmsu init", Args: []string{"."}, Printer: bundle.Printer("en"), Flags: map[string]string{}, Stdout: new(bytes.Buffer)}
}

func TestRefusals(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	c := fixture(t, "exit 1")
	dir, _ := os.Getwd()
	for _, tc := range []struct {
		arg  string
		code contract.Code
	}{{"missing/..", "TMSU_INVALID"}, {".", "TMSU_EXISTS"}} {
		if err := os.MkdirAll(".tmsu", 0o700); err != nil {
			t.Fatal(err)
		}
		c.Args = []string{tc.arg}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: tc.code, Exit: 2}, dir)
	}
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestRuntime(t *testing.T) {
	for _, script := range []string{"echo truncated", "exit 9"} {
		c := fixture(t, script)
		if err := os.Mkdir(".tmsu", 0o700); err != nil {
			t.Fatal(err)
		}
		writeDatabase(t)
		c.Path = "tmsu info"
		c.Args = nil
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := m.Registry().Decide(handle(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatal(got)
		}
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		sig  os.Signal
		want contract.Verdict
	}{{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: 130}}, {syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: 143}}} {
		c := fixture(t, ": > marker\nexec /bin/sleep 30")
		m, err := contract.ParseManifest(manifest, "")
		if err != nil {
			t.Fatal(err)
		}
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: "marker", Signal: tc.sig, Want: tc.want}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}

func TestLocalPaths(t *testing.T) {
	c := fixture(t, "printf 'fruit\\n'")
	if err := os.MkdirAll("root/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("root/child", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".tmsu", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"root/a", "-name"} {
		if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeDatabase(t)
	c.Path = "tmsu tag"
	for _, path := range []string{"link/../a", "-name"} {
		c.Args = []string{path, "fruit"}
		c.Flags["dry-run"] = "true"
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		delete(c.Flags, "dry-run")
		c.Path = "tmsu tags"
		c.Args = []string{path}
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatal(out)
		}
		c.Path = "tmsu tag"
	}
	if !bytes.Contains(c.Stdout.(*bytes.Buffer).Bytes(), []byte("1 result")) {
		t.Fatal(c.Stdout)
	}
}

func TestLocalDatabase(t *testing.T) {
	c := fixture(t, `[ -z "$TMSU_DB" ] && [ "$1" = -D ] && [ "$2" = .tmsu/db ] && [ "$3" = repair ] && [ "$4" = . ] || exit 9`)
	t.Setenv("TMSU_DB", t.TempDir()+"/remote.db")
	c.Path = "tmsu repair"
	c.Args = nil
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	invalid := contract.Verdict{Lead: "TMSU_INVALID", Exit: 2}
	providertest.Refuses(t, Provider, c, invalid, dir)
	if err := os.Mkdir(".tmsu", 0o700); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, invalid, dir)
	writeDatabase(t)
	if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired || !strings.Contains(out.Errors[0].Message, "repair") {
		t.Fatal(out)
	}
	c.Flags["force"] = "true"
	if out := handle(t.Context(), c); len(out.Errors) != 0 {
		t.Fatal(out)
	}
	if err := os.Truncate(".tmsu/db", 100); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, invalid, dir)
}

func TestUnresolvedRepair(t *testing.T) {
	c := fixture(t, "echo 'old: missing'")
	if err := os.Mkdir(".tmsu", 0o700); err != nil {
		t.Fatal(err)
	}
	writeDatabase(t)
	c.Path = "tmsu repair"
	c.Args = nil
	c.Flags["force"] = "true"
	if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != contract.Runtime {
		t.Fatal(out)
	}
}
