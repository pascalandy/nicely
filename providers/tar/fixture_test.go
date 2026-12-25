package tar

import (
	"archive/tar"
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake answers as GNU tar does. FAKE names a folder with the result of each operation.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 'tar (GNU tar) 1.35'; exit 0; fi
[ "$LC_ALL" = C ] && [ -z "$TAR_OPTIONS" ] || exit 9
for a; do case "$a" in --file=*) file="${a#--file=}";; --directory=*) folder="${a#--directory=}";; esac; done
EXTRA
case "$1" in
--create|--append|--update|--concatenate|--delete) /bin/cp "$FAKE/result.tar" "$file";;
--list) while IFS= read -r line; do printf 'block 0: %s\n' "$line"; done <"$FAKE/listing"; echo "block ${END:-3}: ** Block of NULs **";;
--extract) if [ "$2" = --to-stdout ]; then printf alpha; else /bin/cp -R "$FAKE/tree/." "$folder"; fi;;
--compare) /bin/cat "$FAKE/comparison"; [ ! -e "$FAKE/lost" ] || echo "$0: \"d\": Warning: Cannot stat: No such file or directory" >&2; exit 1;;
esac
`

const listing = `-rw-r--r-- 1000/1000         5 2026-01-02 03:04:05 "a.txt"
drwxr-xr-x 1000/1000         0 2026-01-02 03:04:05 "d/"
-rw-r--r-- 1000/1000         4 2026-01-02 03:04:05 "d/b.txt"
`

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func install(t *testing.T, extra string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "tar"), []byte(strings.Replace(fake, "EXTRA", extra, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

type header = tar.Header

func file(name string) header { return header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644} }

// archive builds an archive. Each regular file holds content, or nothing when its name is "empty".
func archive(t *testing.T, content string, headers ...header) string {
	t.Helper()
	var out bytes.Buffer
	w := tar.NewWriter(&out)
	for _, h := range headers {
		text := ""
		if h.Typeflag == tar.TypeReg && h.Name != "empty" {
			text = content
		}
		h.Size, h.ModTime = int64(len(text)), time.Unix(1_000_000_000, 0)
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// folder holds the inputs of each test, and becomes the current folder.
func folder(t *testing.T) string {
	t.Helper()
	dir, fixtures := t.TempDir(), t.TempDir()
	t.Chdir(dir)
	t.Setenv("FAKE", fixtures)
	t.Setenv("TAR_OPTIONS", "--remove-files")
	write(t, "a.txt", "alpha")
	write(t, "a.tar", archive(t, "alpha", file("a.txt"), file("empty")))
	write(t, "linked.tar", archive(t, "alpha", file("a.txt"), header{Name: "h", Typeflag: tar.TypeLink, Linkname: "a.txt"}))
	write(t, "a.tar.gz", "\x1f\x8b\x08"+strings.Repeat("x", 600))
	write(t, "junk.tar", "junk")
	write(t, "cut.tar", archive(t, "alpha", file("a.txt"))[:1024])
	write(t, "kept", "kept")
	for _, name := range []string{"box", "locked"} {
		if err := os.Mkdir(name, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, "box/a.txt", "mine")
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, "secret", "secret")
	if err := os.Chmod("secret", 0); err != nil {
		t.Fatal(err)
	}
	write(t, fixtures+"/listing", listing)
	write(t, fixtures+"/comparison", "\"a.txt\": Mod time differs\n")
	if err := os.MkdirAll(fixtures+"/tree/d", 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, fixtures+"/tree/a.txt", "alpha")
	write(t, fixtures+"/tree/d/b.txt", "beta")
	return dir
}

func result(t *testing.T, content string) {
	t.Helper()
	write(t, os.Getenv("FAKE")+"/result.tar", content)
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

func callOf(t *testing.T, line string) provider.Call {
	t.Helper()
	words := strings.Fields(line)
	call := provider.Call{Path: "tar " + words[0], Flags: map[string]string{}, Lists: map[string][]string{}, Printer: printer(t), Mode: contract.NonInteractive}
	for _, word := range words[1:] {
		if name, value, found := strings.Cut(strings.TrimPrefix(word, "--"), "="); strings.HasPrefix(word, "--") {
			switch {
			case name == "exclude":
				call.Lists[name] = append(call.Lists[name], value)
			case found:
				call.Flags[name] = value
			default:
				call.Flags[name] = "true"
			}
			continue
		}
		call.Args = append(call.Args, word)
	}
	return call
}

func run(t *testing.T, line string) (contract.Outcome, contract.Verdict, string) {
	t.Helper()
	var text bytes.Buffer
	call := callOf(t, line)
	call.Stdout = &text
	out := Provider.Handlers[call.Path](t.Context(), call)
	return out, registry(t).Decide(out), text.String()
}

func private(t *testing.T, dir string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(dir, ".ncly-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("private folders stay: %v %v", left, err)
	}
}

func data(out contract.Outcome) fields {
	values, _ := out.Data.(fields)
	return values
}
