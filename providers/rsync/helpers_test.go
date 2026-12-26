package rsync

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

const version = `if [ "$1" = "--version" ]; then echo "rsync  version 3.5.2-g41bbd895  protocol version 33"; exit 0; fi
for last in "$@"; do :; done
`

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

// fake puts a script in place of rsync. The variable last holds the last argument.
func fake(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "rsync"), "#!/bin/sh\n"+version+script)
	if err := os.Chmod(filepath.Join(bin, "rsync"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func put(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func newCall(t *testing.T, path string, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: path, Args: args, Flags: map[string]string{}, JSON: true, Printer: testPrinter(t)}
}

func run(t *testing.T, call provider.Call) (fields, contract.Verdict) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	out := Provider.Handlers[call.Path](t.Context(), call)
	data, _ := out.Data.(fields)
	return data, m.Registry().Decide(out)
}

func wantCode(t *testing.T, call provider.Call, code contract.Code, exit int) {
	t.Helper()
	if _, v := run(t, call); v.Lead != code || int(v.Exit) != exit {
		t.Fatalf("%s: got %+v, want %s with exit %d", call.Path, v, code, exit)
	}
}
