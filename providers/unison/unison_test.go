package unison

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

func setup(t *testing.T) provider.Call {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "unison sync", Args: []string{t.TempDir(), t.TempDir()}, Flags: map[string]string{}, JSON: true, Printer: bundle.Printer("en")}
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "unison"), []byte("#!/bin/sh\nif [ \"$1\" = -version ]; then echo 'unison version 2.54.0'; exit 0; fi\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func TestContract(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	c := setup(t)
	t.Setenv("PATH", "")
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, c.Args...)
	fake(t, "exit 3")
	a, b := c.Args[0], c.Args[1]
	for _, args := range [][]string{{a, a}, {a, "ssh://host/root"}, {a, "socket://host/root"}, {a, b, "../x"}, {a, b, "missing/../x"}} {
		c.Args = args
		if len(args) == 3 {
			c.Path = "unison path"
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}, a, b)
	}
}

func TestOutcomes(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")
	if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != contract.ConfirmationRequired {
		t.Fatal(out)
	}
	c.Flags["force"] = "true"
	var buf bytes.Buffer
	c.JSON = false
	c.Stdout = &buf
	if out := handle(t.Context(), c); len(out.Errors) != 0 || buf.String() != "Synchronization finished. Skipped items: 0\n" {
		t.Fatal(out, buf.String())
	}
	for script, code := range map[string]contract.Code{"exit 1": contract.Runtime, "exit 2": "UNISON_INCOMPLETE", "exit 3": contract.Runtime} {
		fake(t, script)
		if out := handle(t.Context(), c); len(out.Errors) != 1 || out.Errors[0].Code != code {
			t.Fatal(out)
		}
	}
}

func TestCancel(t *testing.T) {
	c := setup(t)
	c.Flags["force"] = "true"
	marker := filepath.Join(t.TempDir(), "start")
	fake(t, `: >"`+marker+`"; exec /bin/sleep 10`)
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: syscall.SIGINT, Want: contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}, Paths: c.Args}, func(ctx context.Context) contract.Outcome { return handle(ctx, c) })
}

func TestFolderArguments(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-notes", "other", "other/nested"} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("other/nested", "link"); err != nil {
		t.Fatal(err)
	}
	for _, first := range []string{"link/..", "missing/../-notes", "other/nested"} {
		c.Args = []string{first, "other"}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}, "other", "-notes")
	}
	c.Args = []string{"-notes", "other"}
	c.Flags["force"] = "true"
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		if out := handle(t.Context(), c); len(out.Errors) != 0 {
			t.Fatal(out)
		}
	}
}

func TestInvalidRootsAndSelectors(t *testing.T) {
	c := setup(t)
	fake(t, "exit 3")
	a, b := c.Args[0], c.Args[1]
	file := filepath.Join(a, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	invalid := contract.Verdict{Lead: "UNISON_INVALID_INPUT", Exit: 2}
	for _, arg := range []string{file, filepath.Join(a, "missing"), os.Getenv("HOME")} {
		c.Args = []string{arg, b}
		providertest.Refuses(t, Provider, c, invalid, a, b)
	}
	c.Path = "unison path"
	for _, arg := range []string{".", "/tmp/x", "a/./x", "ssh://host/x"} {
		c.Args = []string{a, b, arg}
		providertest.Refuses(t, Provider, c, invalid, a, b)
	}
	c.Path = "unison prefer"
	c.Args = []string{a, b, "other"}
	providertest.Refuses(t, Provider, c, invalid, a, b)
}

func TestPreferences(t *testing.T) {
	c := setup(t)
	c.Path = "unison prefer"
	c.Flags["force"] = "true"
	for i, side := range []string{"left", "right"} {
		fake(t, `case "$*" in
 *"-fastcheck false -perms 0 -dontchmod -prefer "* ) ;;
 *) exit 3 ;;
esac
for last do :; done
test "$last" = "$`+[]string{"1", "2"}[i]+`" || exit 3`)
		c.Args = append(c.Args[:2], side)
		if out := handle(t.Context(), c); len(out.Errors) > 0 {
			t.Fatal(out)
		}
	}
}

func TestHistoryFailures(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")
	history := filepath.Join(os.Getenv("HOME"), ".ncly-unison")
	if err := os.WriteFile(history, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: contract.Runtime, Exit: 1}
	providertest.Refuses(t, Provider, c, want, c.Args...)
	t.Setenv("HOME", "")
	providertest.Refuses(t, Provider, c, want, c.Args...)
}

func TestSkippedItems(t *testing.T) {
	c := setup(t)
	fake(t, "printf '  skipped: note (conflict)\\n' >&2; exit 1")
	var buf bytes.Buffer
	c.Stdout = &buf
	c.JSON = false
	c.Flags["force"] = "true"
	out := handle(t.Context(), c)
	if len(out.Errors) > 0 || !bytes.Contains(buf.Bytes(), []byte(`Skipped "note (conflict)"`)) {
		t.Fatalf("%+v %q", out, buf.String())
	}
	data := out.Data.(map[string]any)
	if data["skipped"] != 1 || data["items"].([]string)[0] != "note (conflict)" {
		t.Fatal(data)
	}
}
