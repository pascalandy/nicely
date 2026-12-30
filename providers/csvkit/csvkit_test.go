package csvkit

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/csvkit/client"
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

func fixture(t *testing.T, path string) (provider.Call, contract.Registry) {
	t.Helper()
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
	input := filepath.Join(t.TempDir(), "cities.csv")
	if err := os.WriteFile(input, []byte("city\nRome\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "csvkit " + path, Args: []string{input}, Printer: bundle.Printer("en"), JSON: true}, m.Registry()
}

func fake(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	data := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo '" + name + " 2.2.0'; exit 0; fi\n" + script
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
	if name == "csvsql" {
		if err := os.WriteFile(filepath.Join(dir, "sql2csv"), []byte("#!/bin/sh\necho sql2csv 2.2.0"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestMissingProgram(t *testing.T) {
	c, r := fixture(t, "count")
	t.Setenv("PATH", t.TempDir())
	for path := range Provider.Handlers {
		c.Path = path
		if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.PrereqMissing || got.Exit != 78 {
			t.Fatalf("%s: %+v", path, got)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	c, _ := fixture(t, "insert")
	fake(t, "csvsql", "exit 1")
	c.Args = append(c.Args, c.Args[0])
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: client.CodeInput, Exit: 2}, filepath.Dir(c.Args[0]))
}

func TestOccupied(t *testing.T) {
	c, _ := fixture(t, "create")
	fake(t, "csvsql", "exit 1")
	path := c.Args[0] + ".db"
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Args = append(c.Args, path)
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, filepath.Dir(path))
}

func TestRuntime(t *testing.T) {
	c, r := fixture(t, "count")
	for _, script := range []string{"echo bad", "exit 1"} {
		fake(t, "csvstat", script)
		if got := r.Decide(handle(t.Context(), c)); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatal(got)
		}
	}
}

func TestCount(t *testing.T) {
	c, _ := fixture(t, "count")
	fake(t, "csvstat", "echo 1")
	var b bytes.Buffer
	c.JSON = false
	c.Stdout = &b
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || out.Data.(fields)["output"] != "1\n" || b.String() != "1\n" {
		t.Fatal(out, b.String())
	}
}

func TestCancellation(t *testing.T) {
	c, r := fixture(t, "count")
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, "csvstat", ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, r, providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
	}
}
