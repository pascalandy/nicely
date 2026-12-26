package pdfgrep

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

type flags = map[string]string

// tool puts a pdfgrep on PATH that runs script. The script finds all arguments in $all.
func tool(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	text := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'This is pdfgrep version 2.2.0.'; exit 0; fi\ncase \"$LC_ALL\" in *.UTF-8) ;; *) exit 9;; esac\nall=\"$*\"\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(bin, "pdfgrep"), []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// files makes the small folder that the tests search, and enters it.
func files(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for _, folder := range []string{"docs", "real/deep"} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"a.pdf": "x", "b.pdf": "x", "-c.pdf": "x", "real/d.pdf": "x", "docs/s.pdf": "%PDF-1.4\n%%EOF\n", "nul": "a\x00b\n", "a\nb.pdf": "x",
		"list": "five\ngamma\n", "accent": "é.\n", "blank": "five\n\n", "crlf": "five\r\n", "empty": "", "large": strings.Repeat("a", 1<<20+1),
	} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func newCall(t *testing.T, verb string, f flags, lists map[string][]string, args ...string) provider.Call {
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
	return provider.Call{Path: "pdfgrep " + verb, Args: args, Flags: f, Lists: lists, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

// refuses expects one error, no data, and an unchanged folder. The commands only read, so they have no dry run.
func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestArguments(t *testing.T) {
	files(t)
	const start = "--color never --warn-empty --match-prefix-separator \x1f -H -Z "
	for _, tc := range []struct {
		verb  string
		flags flags
		lists map[string][]string
		args  []string
		want  string
	}{
		{"search", nil, nil, []string{"-x", "a.pdf", "-c.pdf"}, "-n -e -x -- a.pdf ./-c.pdf"},
		{"search", flags{"max-count": "5", "before": "0", "after": "2", "pages": "2-3,5"}, nil, []string{"x", "link/../d.pdf"}, "-n -m 5 -B 0 -A 2 --page-range 2-3,5 -e x -- link/../d.pdf"},
		{"matches", flags{"page-labels": "true", "perl-regexp": "true"}, map[string][]string{"also": {"y", "z"}}, []string{"x", "a.pdf"}, "-o --page-number=label -P -e x -e y -e z -- a.pdf"},
		{"count", flags{"recursive": "true", "ignore-case": "true"}, map[string][]string{"include": {"*.txt"}, "exclude": {"a*", "b*"}}, []string{"é", "docs"}, "-c -r --include=*.txt --exclude=a* --exclude=b* -i -e é -- docs"},
		{"pages", flags{"fixed-strings": "true", "ignore-case": "true", "pattern-file": "list"}, nil, []string{"x\ny", "a.pdf"}, "-p -i -F -e x -e y -f list -- a.pdf"},
		{"files", flags{"fixed-strings": "true", "ignore-case": "true", "pattern-file": "accent"}, nil, []string{"a.c", "a.pdf"}, `-l -i -P -e a\.c -e é\. -- a.pdf`},
		{"without", flags{"fixed-strings": "true"}, nil, []string{"é", "a.pdf"}, "-L -F -e é -- a.pdf"},
		{"check", nil, nil, []string{"x", "a.pdf"}, "-q -e x -- a.pdf"},
	} {
		log := filepath.Join(t.TempDir(), "log")
		tool(t, `printf %s "$all" > '`+log+`'; [ "`+tc.verb+`" = without ] || [ "`+tc.verb+`" = check ] || exit 1`)
		if v, _ := run(t, newCall(t, tc.verb, tc.flags, tc.lists, tc.args...)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.want, v)
		}
		if got, _ := os.ReadFile(log); string(got) != start+tc.want {
			t.Errorf("\n got %q\nwant %q", got, start+tc.want)
		}
	}
}
