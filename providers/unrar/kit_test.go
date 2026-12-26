package unrar

import (
	"encoding/json"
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

// fake answers like unrar 7.30 for one archive that holds docs, docs/c.txt, and a.txt. An extra script can act first.
const fake = `#!/bin/sh
if [ "$1" = -version ]; then echo 'UNRAR 7.30 freeware'; exit 0; fi
[ "$LC_ALL" = C.UTF-8 ] && [ "$2" = -cfg- ] || exit 99
for last; do :; done
listing() { printf '\nUNRAR 7.30 freeware\n\nArchive: x\nDetails: %s\n\n        Name: docs\n        Type: Directory\n\n        Name: docs/c.txt\n        Type: File\n        Size: 7\n Packed size: 7\n       CRC32: EBAB958D\n Compression: RAR 5.0(v50) -m0 -md=128k\n\n        Name: a.txt\n        Type: File\n        Size: 6\n Packed size: 6\n\n' "RAR 5"; }
EXTRA
case "$1" in
lt) listing;;
l) printf '\nUNRAR 7.30 freeware\n\n----\n                    13                    3\n\n';;
p) echo hello;;
x|e) /bin/mkdir -p "$last/docs"; echo nested > "$last/docs/c.txt"; echo hello > "$last/a.txt";;
esac
`

// whole is the shortest RAR 5 file: the mark, then an end block.
const whole = "Rar!\x1a\x07\x01\x00....\x03\x05\x00\x00"

func tool(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	put(t, filepath.Join(bin, "unrar"), strings.Replace(fake, "EXTRA", extra, 1))
	if err := os.Chmod(filepath.Join(bin, "unrar"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

// one makes the fake list a single entry of the given lines.
func one(lines, size string) string {
	return `case "$1" in lt) printf '\nU\n\nArchive: x\nDetails: RAR 5\n\n` + lines + `\n\n'; exit 0;; l) printf 'x\n ` + size + ` 1\n'; exit 0;; esac`
}

// say makes the fake fail like unrar after the listing.
func say(exit, text string) string {
	return `case "$1" in l|lt) ;; *) echo '` + text + `' >&2; exit ` + exit + `;; esac`
}

func put(t *testing.T, path, data string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func printer(t *testing.T) *i18n.Printer {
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

func call(t *testing.T, path string, set flags, args ...string) provider.Call {
	t.Helper()
	return provider.Call{Path: "unrar " + path, Args: args, Flags: set, JSON: true, Printer: printer(t)}
}

// done runs a call that must succeed, and gives its data as JSON does.
func done(t *testing.T, c provider.Call) map[string]any {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	if got := registry(t).Decide(out); got.Exit != contract.ExitOK {
		t.Fatalf("%s %v %v: %+v", c.Path, c.Args, c.Flags, out)
	}
	raw, err := json.Marshal(out.Data)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func fails(t *testing.T, c provider.Call, code contract.Code, exit contract.ExitCode) {
	t.Helper()
	if got := registry(t).Decide(Provider.Handlers[c.Path](t.Context(), c)); got.Lead != code || got.Exit != exit {
		t.Errorf("%s %v: got %+v, want %s with exit %d", c.Path, c.Args, got, code, exit)
	}
}

// clean requires that no private folder stays.
func clean(t *testing.T, dir string) {
	t.Helper()
	if left, _ := filepath.Glob(filepath.Join(dir, ".ncly-*")); len(left) > 0 {
		t.Errorf("private folders stay: %v", left)
	}
}
