package librsvg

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

// fake answers with the files that the real rsvg-convert wrote in client/testdata.
// An extra script can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'rsvg-convert version 2.63.4'; exit 0; fi
[ "$RSVG_LOG$LC_ALL$LANGUAGE" = 1C ] || exit 9
while [ $# -gt 0 ]; do case "$1" in
--format=*) type="${1#*=}";; --output=*) out="${1#*=}";; --) shift; break;; esac; shift; done
name=draw; [ $# = 2 ] && name=two
EXTRA
exec /bin/cp "$DATA/$name.$type.real" "$out"
`

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "rsvg-convert"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func writeFile(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall takes the input first for each command.
func newCall(t *testing.T, verb string, f flags, input, output string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	if f == nil {
		f = flags{}
	}
	args := []string{input, output}
	if verb == "pages" {
		args = []string{output, input}
	}
	return provider.Call{Path: "librsvg " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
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
	tool(t, `echo 'reference "#x" does not exist'`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "draw.svg"), "<svg/>")
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.png"}} {
		var stdout bytes.Buffer
		call := newCall(t, "render", flags{"dry-run": tc.dry}, input, filepath.Join(dir, "x.png"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		text := stdout.String()
		if v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "40 x 20 px.") || !strings.Contains(text, "broken references 1,") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}
