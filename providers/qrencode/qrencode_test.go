package qrencode

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/qrencode/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers with the files that the real qrencode wrote in client/testdata.
// It reads -t and -o, and an extra script can act before it answers.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'qrencode version 4.1.1'; exit 0; fi
all="$*"
while [ $# -gt 0 ]; do case "$1" in
-t) type="$2"; shift 2;; -o) out="$2"; shift 2;; -m) margin="$2"; shift 2;; -M) micro=1; shift;; -S) split=1; shift;; --) break;; *) shift;; esac; done
EXTRA
if [ -n "$split" ]; then
  for n in 01 02; do
    if [ "$type" = ASCII ]; then /bin/cat "$DATA/part-$n.txt" > "${out%.txt}-$n.txt"; else /bin/cat "$DATA/part-$n.png" > "$out-$n"; fi
  done
elif [ "$out" != - ]; then /bin/cat "$DATA/micro.$type" > "$out"
elif [ -n "$micro" ]; then /bin/cat "$DATA/modules.txt"
elif [ "$margin" = 0 ]; then /bin/cat "$DATA/show.txt"
else /bin/cat "$DATA/show.$type"; fi
`

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "qrencode"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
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
	return provider.Call{Path: "qrencode " + verb, Args: args, Flags: flags, JSON: true, Printer: bundle.Printer("en")}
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

// small matches the options of client/testdata/micro.*.
func small(more ...string) map[string]string {
	flags := map[string]string{"text": "1", "size": "2", "margin": "1"}
	for i := 0; i < len(more); i += 2 {
		flags[more[i]] = more[i+1]
	}
	return flags
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestSplit(t *testing.T) {
	flags := map[string]string{"text": "a", "symbol-version": "1", "size": "1"}
	tool(t, "")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	dir := t.TempDir()
	output := filepath.Join(dir, "p.png")
	dry := map[string]string{"text": "a", "symbol-version": "1", "dry-run": "true"}
	if v, data := run(t, newCall(t, "split", dry, output)); v.Exit != 0 || data["symbols"] != 2 || names(t, dir) != "" {
		t.Fatalf("dry run: %+v %v", v, data)
	}
	if v, data := run(t, newCall(t, "split", flags, output)); v.Exit != 0 || data["symbols"] != 2 || names(t, dir) != "p-01.png p-02.png" {
		t.Fatalf("run: %+v %v", v, data)
	}
	if names(t, temp) != "" {
		t.Errorf("temporary files stay: %s", names(t, temp))
	}

	// Another writer takes the second name after the check of the destinations.
	late := t.TempDir()
	taken := filepath.Join(late, "p-02.png")
	tool(t, `if [ "$type" = PNG ]; then echo other > '`+taken+`'; fi`)
	if v, _ := run(t, newCall(t, "split", flags, filepath.Join(late, "p.png"))); v.Lead != client.CodePartialOutput || v.Exit != contract.ExitRuntime {
		t.Errorf("partial: %+v", v)
	}
	if raw, _ := os.ReadFile(taken); string(raw) != "other\n" || names(t, late) != "p-01.png p-02.png" {
		t.Errorf("partial: %s", names(t, late))
	}

	// A bad second image publishes none of them.
	tool(t, `if [ "$type" = PNG ]; then for n in 01 02; do /bin/cat "$DATA/part-01.png" > "$out-$n"; done; exit 0; fi`)
	bad := t.TempDir()
	if v, _ := run(t, newCall(t, "split", flags, filepath.Join(bad, "p.png"))); v.Lead != contract.Runtime || names(t, bad) != "" {
		t.Errorf("bad image: %+v, %s", v, names(t, bad))
	}
}

func TestShow(t *testing.T) {
	tool(t, "")
	for _, style := range []string{"ascii", "ascii-inverted", "utf8", "utf8-inverted", "ansi", "ansi256", "ansiutf8", "ansiutf8-inverted", "ansi256utf8"} {
		v, data := run(t, newCall(t, "show", map[string]string{"text": "hi", "style": style, "margin": "3"}))
		if v.Exit != 0 || data["modules"] != 21 || data["style"] != style {
			t.Errorf("%s: %+v", style, v)
		}
		// The drawing of a margin of 3 is wrong for a margin of 4.
		if v, _ := run(t, newCall(t, "show", map[string]string{"text": "hi", "style": style})); v.Lead != contract.Runtime {
			t.Errorf("%s with another margin: %+v", style, v)
		}
	}
	var stdout bytes.Buffer
	call := newCall(t, "show", map[string]string{"text": "hi", "margin": "3"})
	call.JSON, call.Stdout = false, &stdout
	want, err := os.ReadFile("client/testdata/show.UTF8")
	if v, _ := run(t, call); err != nil || v.Exit != 0 || !bytes.Equal(stdout.Bytes(), want) {
		t.Errorf("printed drawing: %+v %q", v, stdout.String())
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	for want, flags := range map[string]map[string]string{"Would write": small("dry-run", "true"), "Wrote": small()} {
		var stdout bytes.Buffer
		call := newCall(t, "micro", flags, filepath.Join(dir, "x.png"))
		call.JSON, call.Stdout = false, &stdout
		if want == "Wrote" && names(t, dir) != "" {
			t.Fatal("the dry run wrote a file")
		}
		if v, _ := run(t, call); v.Exit != 0 || !strings.HasPrefix(stdout.String(), want) {
			t.Errorf("%+v %q", v, stdout.String())
		}
		if want == "Wrote" {
			if err := os.Remove(filepath.Join(dir, "x.png")); err != nil {
				t.Fatal(err)
			}
		}
	}
}
