package weasyprint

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

// fake answers with a file that the real weasyprint wrote in client/testdata.
// An extra script can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'WeasyPrint version 70.0'; exit 0; fi
[ "$1" = --allowed-protocols=file,data ] || exit 9
name=blank
while [ "$1" != -- ]; do case "$1" in
--stylesheet=*) name=two;; --attachment=*) name=attach;; --pdf-forms) name=form;; --pdf-tags) name=tags;;
--pdf-variant=*) name="${1##*/}";; esac; shift; done
out="$3"
EXTRA
exec /bin/cp "$DATA/$name.pdf.real" "$out"
`

type (
	flags = map[string]string
	lists = map[string][]string
)

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "weasyprint"), []byte(script), 0o700); err != nil {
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

func newCall(t *testing.T, f flags, l lists, input, output string) provider.Call {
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
	return provider.Call{Path: "weasyprint render", Args: []string{input, output}, Flags: f, Lists: l, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := render(t.Context(), c)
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
	tool(t, `echo 'WARNING: Ignored x' >&2`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.html"), "<p>")
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.pdf"}} {
		var stdout bytes.Buffer
		call := newCall(t, flags{"dry-run": tc.dry}, nil, input, filepath.Join(dir, "x.pdf"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		text := stdout.String()
		if v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "pages 1,") || !strings.Contains(text, "other warnings 1.") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}
