package poppler

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake prints what the real pdftotext prints for a small document. An extra script can act before it.
const fake = `#!/bin/sh
if [ "$1" = -v ]; then echo 'pdftotext version 26.11.0' >&2; exit 0; fi
[ "$LC_ALL" = C ] || exit 9
all="$*"; for out; do in="$last"; last="$out"; done
EXTRA
[ "$out" = - ] || [ "$all" = -listenc ] || exit 8
page() { printf '<html>\n<head>\n<title></title>\n</head>\n<body>\n%s</body>\n</html>\n' "$1"; }
case "$all" in
-listenc) printf 'Available encodings are:\nLatin1\nUTF-8\n';;
-htmlmeta*) printf '<html>\n<head>\n</head>\n<body>\n<pre>\nR&D caf\303\251\n\f</pre>\n</body>\n</html>\n';;
-bbox*) page '<doc><page><block><line><word>One</word></line></block></page></doc>';;
-tsv*) printf 'level\tpage_num\tpar_num\tblock_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n1\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###PAGE###\n3\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###FLOW###\n4\t1\t0\t0\t0\t0\t0\t0\t4\t3\t-1\t###LINE###\n5\t1\t0\t0\t0\t0\t0\t0\t4\t3\t100\tOne\n';;
*Latin1*-nopgbrk*) printf 'One caf\351\n';;
*Latin1*) printf 'One caf\351\n\f';;
*-nopgbrk*) printf 'One caf\303\251\n';;
*) printf 'One caf\303\251\n\f';;
esac
`

type flags = map[string]string

var verbs = []string{"text", "layout", "raw", "html", "words", "blocks", "table"}

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "pdftotext"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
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

func newCall(t *testing.T, verb string, f flags, args ...string) provider.Call {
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
	return provider.Call{Path: "poppler " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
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

func TestOutputs(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	input := writeFile(t, filepath.Join(t.TempDir(), "a.pdf"), "x")
	for _, verb := range verbs {
		dir := t.TempDir()
		output := filepath.Join(dir, "x")
		v, data := run(t, newCall(t, verb, flags{"dry-run": "true"}, input, output))
		if v.Exit != 0 || data["overwrite"] != false || data["pages"] != 1 || names(t, dir) != "" {
			t.Errorf("dry run of %s: %+v %v", verb, v, data)
		}
		v, data = run(t, newCall(t, verb, nil, input, output))
		raw, err := os.ReadFile(output)
		info, statErr := os.Stat(output)
		if err != nil || statErr != nil {
			t.Fatalf("%s: %+v %v %v", verb, v, err, statErr)
		}
		if v.Exit != 0 || data["bytes_written"] != int64(len(raw)) || info.Mode().Perm() != 0o600 || names(t, dir) != "x" {
			t.Errorf("%s: %+v %v", verb, v, data)
		}
		if verb == "html" && !strings.Contains(string(raw), "R&amp;D café\n") {
			t.Errorf("html: %s", raw)
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a private folder stays: %s", left)
	}
}

func TestOptions(t *testing.T) {
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
	for _, tc := range []struct {
		verb, args, want string
		flags            flags
		unencoded        int
	}{
		{
			"text", "-f 2 -l 3 -x 0 -y 5 -W 10 -H 20 -remove-hyphens none -colspacing 0.5 -nodiag -urls -enc UTF-8", "One café\n\f",
			flags{"first-page": "2", "last-page": "3", "crop": "0,5,10,20", "hyphens": "none", "column-spacing": "0.5", "no-diagonal": "true", "urls": "true"},
			0,
		},
		{"layout", "-layout -enc Latin1", "One caf\xe9\n\f", flags{"encoding": "Latin1"}, 0},
		{"raw", "-raw -enc UTF-8 -nopgbrk", "One café\n", flags{"no-page-breaks": "true"}, 0},
		{"text", "-enc ASCII7", "One café\n\f", flags{"encoding": "ASCII7"}, 1},
	} {
		log := filepath.Join(t.TempDir(), "log")
		tool(t, `echo "$all" >> '`+log+`'`)
		output := filepath.Join(dir, "x")
		v, data := run(t, newCall(t, tc.verb, tc.flags, input, output))
		raw, _ := os.ReadFile(output)
		if v.Exit != 0 || string(raw) != tc.want || data["unencoded"] != tc.unencoded {
			t.Errorf("%s: %+v %v %q", tc.args, v, data, raw)
		}
		if calls, _ := os.ReadFile(log); !strings.HasSuffix(string(calls), tc.args+" -- "+input+" -\n") && !strings.HasPrefix(string(calls), tc.args) {
			t.Errorf("%s: called with %s", tc.args, calls)
		}
		if err := os.Remove(output); err != nil {
			t.Fatal(err)
		}
	}
}

func TestText(t *testing.T) {
	tool(t, "echo 'Syntax Error: No font in show' >&2")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.pdf"), "x")
	for dry, want := range map[string]string{"true": "Would write", "false": "Wrote"} {
		var stdout bytes.Buffer
		call := newCall(t, "text", flags{"dry-run": dry, "encoding": "ASCII7"}, input, dir+"/"+dry)
		call.JSON, call.Stdout = false, &stdout
		v, data := run(t, call)
		text := stdout.String()
		if v.Exit != 0 || data["document_warnings"] != 1 || !strings.HasPrefix(text, want+` "`+dir+"/"+dry+`": `) ||
			!strings.Contains(text, "Pages: 1. Words: 2.") || !strings.Contains(text, "Warnings about the document: 1.") || !strings.Contains(text, "by the encoding: 1.") {
			t.Errorf("%+v %q", v, text)
		}
	}
}

func TestEncodings(t *testing.T) {
	for script, want := range map[string]string{
		"": "Latin1\nUTF-8\n", "echo other; exit 0": "", "echo 'Available encodings are:'; exit 0": "",
		"printf 'Available encodings are:\\na b\\n'; exit 0": "", "exit 3": "",
	} {
		tool(t, script)
		var stdout bytes.Buffer
		call := newCall(t, "encodings", nil)
		call.JSON, call.Stdout = false, &stdout
		v, data := run(t, call)
		if stdout.String() != want || (want != "") != (v.Exit == 0 && data["count"] == 2) || want == "" && (v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime) {
			t.Errorf("%q: %+v %v %q", script, v, data, stdout.String())
		}
	}
}

func TestPaths(t *testing.T) {
	tool(t, `[ -f "$in" ] || exit 7`)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-a.pdf", "-x", "-x"},
		{"-", "a b", "a b"},
		{"link/../a.pdf", "link/../y", "real/y"},
	} {
		writeFile(t, tc.input, "x")
		if v, _ := run(t, newCall(t, "text", flags{"dry-run": "true"}, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, "text", nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
}
