package mupdftools

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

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

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// probeOK is what the probe of an unlocked PDF with two pages prints.
const probeOK = `{"locked":false,"pdf":true,"pages":2,"encrypted":false,"repaired":false}`

// fakeTool puts one mutool on PATH. Its probe prints the given document, and body answers every other run.
// $out holds the path after -o. The script uses only shell builtins, because PATH holds nothing else.
func fakeTool(t *testing.T, document, body string) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "-v" ]; then echo "mutool version 1.28.7"; exit 0; fi
case "$2" in */probe.js) echo '` + document + `'; exit 0 ;; esac
out=""; last=""
for a in "$@"; do if [ "$last" = "-o" ]; then out="$a"; fi; last="$a"; done
` + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "mutool"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, path string, args []string, flags map[string]string) contract.Outcome {
	t.Helper()
	return Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: args, Flags: flags, JSON: true, Printer: testPrinter(t)})
}
