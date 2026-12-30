package monolith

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

// fake answers with the pages and logs that the real monolith wrote in client/testdata. An extra script can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'monolith 2.10.1'; exit 0; fi
[ "$1$2$HTTPS_PROXY" = --domain=blocked.invalid--output=- ] || exit 9
name=page
base=
while [ "$1" != -- ]; do case "$1" in --isolate) name=isolated;; --no-css) name=bare;; --base-url) shift; base="$1";; esac; shift; done
page="$2"; [ $# = 2 ] || exit 9
EXTRA
/bin/cat "$DATA/$name.log" >&2
exec /bin/cat "$DATA/$name.real"
`

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	bin, data := t.TempDir(), assets(t)
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "monolith"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// assets copies the recorded pages and logs, and makes the files that the logs name. The provider reads each one.
func assets(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"page", "bare", "isolated"} {
		page, err := os.ReadFile("client/testdata/" + name + ".real")
		if err != nil {
			t.Fatal(err)
		}
		log, err := os.ReadFile("client/testdata/" + name + ".log")
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, name+".real"), string(page))
		writeFile(t, filepath.Join(dir, name+".log"), strings.ReplaceAll(string(log), "/tmp/work/", dir+"/"))
	}
	for _, name := range []string{"style.css", "more.css", "f.woff2", "red.png", "a.mp3", "v.mp4", "frame.html"} {
		writeFile(t, filepath.Join(dir, name), name)
	}
	writeFile(t, filepath.Join(dir, "app.js"), "var app=\"js-mark\";\n")
	return dir
}

// answer is an extra script that writes a small page and the given lines of the log.
func answer(body string, log ...string) string {
	script := "echo \"file://$page\" >&2\n"
	for _, line := range log {
		script += "echo '" + line + "' >&2\n"
	}
	return script + "printf '%s\\n' '<!-- Saved from local source at 2026-01-01T00:00:00Z using monolith v2.10.1 -->' '<html><body>" + body + "</body></html>'\nexit 0"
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

func newCall(t *testing.T, f flags, input, output string) provider.Call {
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
	return provider.Call{Path: "monolith save", Args: []string{input, output}, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := save(t.Context(), c)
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
	tool(t, answer(`<img src="https://example.com/a.png">`))
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.html"), "<p>a</p>")
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.html"}} {
		var stdout bytes.Buffer
		call := newCall(t, flags{"dry-run": tc.dry}, input, filepath.Join(dir, "x.html"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		text := stdout.String()
		if v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "web files left out 1,") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}

func TestStdoutSilence(t *testing.T) {
	tool(t, answer(`<p>ok</p>`))
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>a</p>")
	for _, dry := range []string{"true", "false"} {
		outDir := t.TempDir()
		var stdout bytes.Buffer
		call := newCall(t, flags{"dry-run": dry}, input, filepath.Join(outDir, "x.html"))
		call.JSON, call.Stdout = true, &stdout
		if v, _ := run(t, call); v.Exit != 0 || stdout.Len() != 0 {
			t.Errorf("json success dry=%s: %+v stdout=%q", dry, v, stdout.String())
		}
	}
	for _, jsonMode := range []bool{true, false} {
		for _, dry := range []string{"true", "false"} {
			var stdout bytes.Buffer
			call := newCall(t, flags{"dry-run": dry}, filepath.Join(dir, "missing.html"), filepath.Join(dir, "x.html"))
			call.JSON, call.Stdout = jsonMode, &stdout
			if v, _ := run(t, call); v.Lead != contract.UsageInvalid || v.Exit != contract.ExitUsage || stdout.Len() != 0 {
				t.Errorf("error json=%t dry=%s: %+v stdout=%q", jsonMode, dry, v, stdout.String())
			}
		}
	}
}
