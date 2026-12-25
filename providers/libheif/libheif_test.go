package libheif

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

// fake answers with the files that the real heif-dec wrote in client/testdata.
// An extra script can act before the last line. The function put writes one file and names it in the log.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo 1.23.7; exit 0; fi
[ "$LC_ALL$LIBHEIF_SECURITY_LIMITS" = C ] || exit 9
all="$*"; for out; do in="$last"; last="$out"; done
dir="${out%/*}"; ext="${out##*.}"
put() { /bin/cp "$DATA/image.${1##*.}" "$dir/$1"; [ -z "$2" ] || printf 'decoding image... 100%%\r\n%s %s\n' "$2" "$dir/$1"; }
EXTRA
put "image.$ext" 'Written to'
`

const (
	two   = `put "image-1.$ext" 'Written to'; put "image-2.$ext" 'Written to'; exit 0`
	depth = `put "image-depth.$ext" 'Depth image written to'`
	meta  = `case "$all" in *--with-exif*) put image.exif;; *--with-xmp*) put image.xmp;; *--extract-mime-item=a/b*) echo data > mime-item.data;; esac`
)

type flags = map[string]string

func tool(t *testing.T, extra string) {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := strings.Replace(fake, "EXTRA", "DATA='"+data+"'\n"+extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "heif-dec"), []byte(script), 0o700); err != nil {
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
	if verb == "item" && len(args) == 2 {
		args = []string{args[0], "a/b", args[1]}
	}
	return provider.Call{Path: "libheif " + verb, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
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
	tool(t, meta+"\necho 'Warning: odd' >&2; echo 'Invalid ICC profile. Writing PNG file without ICC.' >&2")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.heic"), "x")
	for _, tc := range []struct{ verb, dry, output, want, left string }{
		{"convert", "true", "x.png", "Would write \"" + dir + "/x.png\": 64 x 48 px", ""},
		{"exif", "true", "x", "Would write \"" + dir + "/x\": 34 B.", ""},
		{"convert", "false", "x.png", "Wrote \"" + dir + "/x.png\": 64 x 48 px", "x.png"},
		{"exif", "false", "y", "Wrote \"" + dir + "/y\": 34 B.", "x.png y"},
	} {
		var stdout bytes.Buffer
		call := newCall(t, tc.verb, flags{"dry-run": tc.dry}, input, dir+"/"+tc.output)
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		lost := strings.Contains(stdout.String(), "Lost metadata blocks: 1. Decoding warnings: 1.")
		if v.Exit != 0 || !strings.HasPrefix(stdout.String(), tc.want) || lost != (tc.verb == "convert") || names(t, dir) != tc.left {
			t.Errorf("%+v: %+v %q, left %q", tc, v, stdout.String(), names(t, dir))
		}
	}
}

func TestDecoders(t *testing.T) {
	for _, tc := range []struct {
		script string
		exit   contract.ExitCode
		count  any
		text   string
	}{
		{`printf 'AVIF decoders:\n- aom = AOM = 3\nuncompressed:\n'; exit 0`, 0, 1, "AVIF: aom (AOM = 3)\n"},
		{`printf 'AVIF decoders:\n'; exit 0`, 0, 0, "No decoder is installed.\n"},
		{`echo other; exit 0`, contract.ExitRuntime, nil, ""},
		{`echo '- aom = AOM'; exit 0`, contract.ExitRuntime, nil, ""},
		{`exit 0`, contract.ExitRuntime, nil, ""},
		{`exit 3`, contract.ExitRuntime, nil, ""},
	} {
		tool(t, tc.script)
		var stdout bytes.Buffer
		call := newCall(t, "decoders", nil)
		call.JSON, call.Stdout = false, &stdout
		lead := contract.Code("")
		if tc.exit != 0 {
			lead = contract.Runtime
		}
		if v, data := run(t, call); v.Exit != tc.exit || v.Lead != lead || data["count"] != tc.count || stdout.String() != tc.text {
			t.Errorf("%s: %+v %v %q", tc.script, v, data, stdout.String())
		}
	}
}
