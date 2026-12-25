package songsee

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fake reports two seconds of audio and answers with a saved image. KIND is probe for the first run,
// which counts the samples, and else the image format. An extra script can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = --version ]; then echo v0.1.6; exit 0; fi
kind=png; slice=
for a; do case "$a" in --format=jpg) kind=jpg;; --duration=0.25) slice='slice: 0.50s + 0.25s => 5512 samples';; esac; done
case "$*" in *--window=64*) kind=probe;; esac
echo "$*" >> "$DATA/calls"
report() { printf 'input: x\ndecoded: 44100 samples @ 22050 Hz\n' >&2; [ -z "$slice" ] || echo "$slice" >&2; }
EXTRA
report
exec /bin/cat "$DATA/$kind"
`

// tool installs the fake as the only program on PATH, and returns the folder of its data.
func tool(t *testing.T, extra string) string {
	t.Helper()
	data, bin := t.TempDir(), t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := range img.Pix {
		img.Pix[i] = byte(i / 64)
	}
	var asPNG, asJPG bytes.Buffer
	if err := png.Encode(&asPNG, opaque(img)); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&asJPG, img, nil); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(data, "probe"), asPNG.String())
	writeFile(t, filepath.Join(data, "png"), asPNG.String())
	writeFile(t, filepath.Join(data, "jpg"), asJPG.String())
	script := strings.Replace(fake, "EXTRA", extra, 1)
	script = strings.Replace(script, "\n", "\nDATA='"+data+"'\n", 1)
	if err := os.WriteFile(filepath.Join(bin, "songsee"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return data
}

func opaque(img *image.RGBA) *image.RGBA {
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	return img
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

// newCall asks for the size of the saved images.
func newCall(t *testing.T, flags map[string]string, args ...string) provider.Call {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{"width": "64", "height": "64"}
	for name, value := range flags {
		all[name] = value
	}
	return provider.Call{Path: "songsee draw", Args: args, Flags: all, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := draw(t.Context(), c)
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

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(t.TempDir(), "a.wav"), "sound")
	for _, tc := range []struct{ dry, want, left string }{{"true", "Would write", ""}, {"false", "Wrote", "x.png"}} {
		var stdout bytes.Buffer
		call := newCall(t, map[string]string{"dry-run": tc.dry}, input, filepath.Join(dir, "x.png"))
		call.JSON, call.Stdout = false, &stdout
		v, _ := run(t, call)
		if text := stdout.String(); v.Exit != 0 || !strings.HasPrefix(text, tc.want) || !strings.Contains(text, "64 x 64 pixels, views 1, audio 2 s.") {
			t.Errorf("%+v %q", v, text)
		}
		if names(t, dir) != tc.left {
			t.Errorf("%s left %q", tc.want, names(t, dir))
		}
	}
}
