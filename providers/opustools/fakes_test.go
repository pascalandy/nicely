package opustools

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

// fake answers with files that the real programs made. An extra script can act before the answer, and the file first before the version.
const fake = `#!/bin/sh
case "$1" in --version|-V) [ ! -f "$DATA/first" ] || . "$DATA/first"; echo "x from opus-tools 0.2 (using libopus 1.6.1)"; exit 0;; esac
echo "$*" >> "$DATA/calls"
result=tone.opus; ranges=; quiet=
case "$0" in *opusdec) result=decoded.pcm;; esac
for a; do case "$a" in --force-wav) result=decoded.wav;; --save-range=*) ranges=${a#--save-range=};; -q) quiet=1;; esac; last=$a; done
EXTRA
case "$0" in *opusinfo) printf 'Processing file "%s"...\n\n' "$last"; [ -n "$quiet" ] || /bin/cat "$DATA/info.txt"; exit 0;; esac
[ -z "$ranges" ] || /bin/cat "$DATA/ranges.txt" > "$ranges"
/bin/cat "$DATA/$result" > "$last"
`

// fakeTools installs the fakes as the only programs on PATH, and returns the folder of their data.
func fakeTools(t *testing.T, extra string) string {
	t.Helper()
	data, bin := t.TempDir(), t.TempDir()
	if err := os.CopyFS(data, os.DirFS("testdata")); err != nil {
		t.Fatal(err)
	}
	script := strings.Replace(fake, "EXTRA", extra, 1)
	script = strings.Replace(script, "\n", "\nDATA='"+data+"'\n", 1)
	for _, name := range []string{"opusenc", "opusdec", "opusinfo"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return data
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
	return provider.Call{Path: "opustools " + verb, Args: args, Flags: flags, JSON: true, Printer: bundle.Printer("en")}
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

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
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
