package kepubify

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers with a book of testdata that kepubify 5.1.0 made from book.epub, or from plain.real for redo.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'kepubify v5.1.0'; exit 0; fi
name=plain
while [ "$1" != -- ]; do case "$1" in
--smarten-punctuation) name=smart;; --css=*) name=css;; --hyphenate) name=on;; --no-hyphenate) name=off;;
--replace=*) name=replace;; --reprocess-kepub) name=redo;; --output=*) out="${1#--output=}";; *) exit 9;; esac; shift; done
[ -f "$2" ] || exit 8
case "$2$out" in *input.epub*.kepub.epub) ;; *) exit 7;; esac
counts='1 converted, 0 copied'
EXTRA
/bin/cp -- "$DATA/$name.real" "$out"
printf 'Kepubify v5.1.0\n\n1 total: %s, 0 skipped, 0 errored\n' "$counts"
`

type (
	flags = map[string]string
	lists = map[string][]string
	edits = map[string]string
)

// gone is the content of a file that edited removes.
const gone = "\x00gone"

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "kepubify"), []byte(script), 0o700); err != nil {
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

func book(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/book.epub")
	if err != nil {
		t.Fatal(err)
	}
	return writeFile(t, path, string(raw))
}

// read returns the files of a book, and their names in order.
func read(t *testing.T, path string) (edits, []string) {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = z.Close() }()
	files, names := edits{}, []string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name], names = string(data), append(names, f.Name)
	}
	return files, names
}

// edited writes a copy of a book with other contents of some files.
func edited(t *testing.T, from, to string, changes edits) string {
	t.Helper()
	files, names := read(t, from)
	for name, data := range changes {
		if _, known := files[name]; !known {
			names = append(names, name)
		}
		files[name] = data
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, name := range names {
		if files[name] == gone {
			continue
		}
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, to, out.String())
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
	return provider.Call{Path: "kepubify convert", Args: []string{input, output}, Flags: f, Lists: l, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := convert(t.Context(), c)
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
	tool(t, "")
	dir := t.TempDir()
	input := book(t, filepath.Join(t.TempDir(), "a.epub"))
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.kepub.epub"}} {
		var stdout bytes.Buffer
		call := newCall(t, flags{"dry-run": tc.dry}, nil, input, filepath.Join(dir, "x.kepub.epub"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		text := stdout.String()
		if v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "chapters 3, Kobo spans 6, replacements 0.") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}
