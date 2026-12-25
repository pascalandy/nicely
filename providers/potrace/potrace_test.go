package potrace

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers with the files that the real potrace wrote in client/testdata.
// The plain PDF file is the first trace. An extra script can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'potrace 1.16. Copyright (C) 2001-2019 Peter Selinger.'; exit 0; fi
while [ $# -gt 0 ]; do case "$1" in
-b) type="$2"; shift 2;; -c) plain=1; shift;; --) shift; break;; *) shift;; esac; done
for last; do :; done
name="${last##*/}"; name="${name%.pbm}"
[ "$type$plain" = pdf1 ] && type=plain
EXTRA
exec /bin/cat "$DATA/$name.$type"
`

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "potrace"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// bitmap copies a real input, whose name selects the answers of the fake.
func bitmap(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile("client/testdata/" + name + ".pbm")
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, filepath.Join(dir, name+".pbm"), string(raw))
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, verb string, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if flags == nil {
		flags = map[string]string{}
	}
	return provider.Call{Path: "potrace " + verb, Args: args, Flags: flags, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func names(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, e := range entries {
		list = append(list, e.Name())
	}
	return strings.Join(list, " ")
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	ring := bitmap(t, t.TempDir(), "ring")
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.svg"}} {
		var stdout bytes.Buffer
		call := newCall(t, "trace", map[string]string{"dry-run": tc.dry}, ring, filepath.Join(dir, "x.svg"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		if text := stdout.String(); v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "shapes 3, images 1.") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}
