package todotxtcli

import (
	"context"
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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T, script string) provider.Call {
	t.Helper()
	sub, _ := fs.Sub(locales, "locales")
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	bin, dir := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin)
	for _, n := range strings.Fields("todo.sh awk basename bash cat date dirname env grep ls mv sed sort tail tr") {
		if err = os.WriteFile(bin+"/"+n, []byte("#!/bin/sh\ncase $1 in --version|-V) echo 'version 99.1'; exit 0;; esac\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(dir+"/todo.txt", []byte("One\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "todotxtcli add", Args: []string{dir, dir + "/out", "Two"}, JSON: true, Printer: bundle.Printer("en")}
}

func TestRefuse(t *testing.T) {
	c := fixture(t, "exit 1")
	dir := c.Args[0]
	c.Args[1] = dir
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "TODOTXTCLI_OCCUPIED", Exit: 2}, dir)
	c.Args[1] = dir + "/out"
	c.Args[2] = "bad\nline"
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Args[2] = "Next"
	t.Setenv("PATH", t.TempDir())
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
}

func TestRuntime(t *testing.T) {
	m, _ := contract.ParseManifest(manifest, "")
	for _, script := range []string{"exit 1", "exit 0", "echo truncated > \"$HOME/todo.txt\""} {
		c := fixture(t, script)
		out := handle(t.Context(), c, "add")
		if v := m.Registry().Decide(out); v.Lead != contract.Runtime || v.Exit != 1 {
			t.Fatalf("%+v %+v", v, out)
		}
		if _, err := os.Stat(c.Args[1]); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestCancellation(t *testing.T) {
	m, _ := contract.ParseManifest(manifest, "")
	for _, tc := range []struct {
		sig  os.Signal
		code contract.Code
		exit contract.ExitCode
	}{{syscall.SIGINT, contract.Interrupted, 130}, {syscall.SIGTERM, contract.Terminated, 143}} {
		marker := t.TempDir() + "/start"
		c := fixture(t, ": > '"+marker+"'\nexec /bin/sleep 30")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: tc.sig, Want: contract.Verdict{Lead: tc.code, Exit: tc.exit}, Paths: []string{c.Args[0]}}, func(ctx context.Context) contract.Outcome { return handle(ctx, c, "add") })
	}
}

func TestHelpers(t *testing.T) {
	for _, name := range strings.Fields("todo.sh awk basename bash cat date dirname env grep ls mv sed sort tail tr") {
		t.Run(name, func(t *testing.T) {
			c := fixture(t, "exit 1")
			if err := os.Remove(os.Getenv("PATH") + "/" + name); err != nil {
				t.Fatal(err)
			}
			providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, c.Args[0])
		})
	}
}

func TestSnapshot(t *testing.T) {
	t.Setenv("TODO_FILE", "forbidden")
	c := fixture(t, `[ -z "$TODO_FILE" ] || exit 1
echo Two >> "$HOME/todo.txt"`)
	var b strings.Builder
	c.JSON = false
	c.Stdout = &b
	out := handle(t.Context(), c, "add")
	if len(out.Errors) != 0 || !strings.Contains(b.String(), "Saved") {
		t.Fatalf("%+v %q", out, b.String())
	}
	for path, want := range map[string]string{c.Args[0]: "One\n", c.Args[1]: "One\nTwo\n"} {
		got, err := os.ReadFile(path + "/todo.txt")
		if err != nil || string(got) != want {
			t.Fatalf("%s %q %v", path, got, err)
		}
	}
}
