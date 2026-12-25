package imagemagick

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
	"github.com/pascalandy/nicely/sdk/providertest"
)

// fake writes a fixed text for each image, and describes each image from its first line.
// A line "P2 wide" gives another size, and "P2 cut" a warning with exit 0, as the real magick gives for a cut JPEG file.
// As the real one, mogrify cuts a path at its last dot. conjure exits 1 after a success, and compare for images that differ.
// The fake logs its arguments, with the private folder as @. EXTRA can act before the answer.
const fake = `#!/bin/sh
if [ "$1" = -version ]; then echo 'Version: ImageMagick 7.1.2-36 Q16-HDRI x86_64'; exit 0; fi
[ "$LC_ALL$MAGICK_PRECISION$MAGICK_CODER_MODULE_PATH$MAGICK_WIDTH_LIMIT$XDG_CONFIG_HOME" = "C9KP$HOME" ] || exit 9
line="$*"; while :; do case "$line" in *"$HOME"*) line="${line%%"$HOME"*}@${line#*"$HOME"}";; *) break;; esac; done
echo "$line" >> "$LOG"
EXTRA
verb=$1; for last; do :; done
draw() { case "$1" in GIF:*) /bin/cp "$DATA/two.gif" "${1#*:}";; *) echo "$image" > "${1#*:}";; esac; }
image='P2 image'; case "$line" in *-coalesce*|*-morph*) image='P2 two images';; esac
case $verb in
identify)
  read -r first < "${last#*:}"; width=4; type=${last%%:*}
  case "$first" in *wide*) width=8;; *cut*) echo 'identify: Premature end of JPEG file (x).' >&2;; esac
  row="$type|$width|2|8|8|Undefined|75|$SIG|$KIND|0"; echo "$row"; case "$type$first" in GIF*|*two*) echo "$row";; esac;;
mogrify) for arg; do case "$arg" in P??:*) path=${arg#*:}; draw "MIFF:${path%.*}.miff";; esac; done;;
conjure|-script)
  while read -r text; do case "$text" in *write*MIFF:*) text=${text##*MIFF:}; text=${text%%[\"\']*}; draw "MIFF:$text";; esac; done < "${last#MSL:}"
  [ $verb = -script ] || exit 1;;
compare) case "$last" in MIFF:*) draw "$last";; esac
  case "$line" in *-subimage-search*) echo "16384 (0.25) @ $PLACE [0.25]" >&2;; *) echo '16384 (0.25)' >&2;; esac; exit 1;;
stream) printf '%s' 0123456789abcdefghijklmn > "$last";;
-bench) draw "$last"; printf '  Performance[1]: 3i 1.500ips 1.000000e 0.100000u 0:02.000\n  Performance[2]: 3i 2.500ips 0.625000e 0.100000u 0:01.200\n' >&2;;
-list) echo "$TABLE";;
*) case "$line" in *+adjoin*) for n in 0 1; do draw "${last%\%d.miff}$n.miff"; done;; *) draw "$last";; esac;;
esac
`

const signature = "66953bc76411840e0bc32cb2b5a4d8a29a829bbd7759e0f2ee47dcce93fb23db"

type flags = map[string]string

// tool puts the fake first, and gives the path of its log.
func tool(t *testing.T, extra string) string {
	t.Helper()
	data, err := filepath.Abs("client/testdata")
	if err != nil {
		t.Fatal(err)
	}
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	script := strings.Replace(fake, "EXTRA", extra, 1)
	if err := os.WriteFile(filepath.Join(bin, "magick"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("DATA", data)
	t.Setenv("LOG", log)
	t.Setenv("SIG", signature)
	t.Setenv("KIND", "sRGB")
	t.Setenv("PLACE", "0,0")
	t.Setenv("MAGICK_WIDTH_LIMIT", "9KP")
	t.Setenv("MAGICK_PRECISION", "2")
	t.Setenv("MAGICK_CODER_MODULE_PATH", "/none")
	return log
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

func newCall(t *testing.T, name string, f flags, args ...string) provider.Call {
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
	return provider.Call{Path: "imagemagick " + name, Args: args, Flags: f, JSON: true, Printer: bundle.Printer("en")}
}

func run(t *testing.T, c provider.Call) (contract.Verdict, fields) {
	t.Helper()
	out := Provider.Handlers[c.Path](t.Context(), c)
	data, _ := out.Data.(fields)
	return registry(t).Decide(out), data
}

// refuses checks both modes of a command that writes, and the only mode of a command that reads.
func refuses(t *testing.T, call provider.Call, want contract.Verdict, dir string) {
	t.Helper()
	switch strings.TrimPrefix(call.Path, "imagemagick ") {
	case "identify", "compare", "find", "benchmark", "list":
		before := names(t, dir)
		if v, data := run(t, call); v != want || data != nil || names(t, dir) != before {
			t.Errorf("%s: got %+v %v, want %+v", call.Path, v, data, want)
		}
	default:
		providertest.Refuses(t, Provider, call, want, dir)
	}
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

// inputs makes a folder with images and scripts, and enters it.
func inputs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	for name, data := range map[string]string{
		"a.pgm": "P2 a", "b.pgm": "P2 b", "wide.pgm": "P2 wide", "cut.pgm": "P2 cut", "text.png": "hello", "old.png": "old", "two.gif": "GIF89a",
		"jobs.txt": "# note\na.pgm -resize '50%' \\\n  -write x.png -delete 0--1\n-read \"x.png\" ( b.pgm -flop ) +append -quality 70 -write y.jpg\n",
		"a.msl":    `<image><read filename="a.pgm"/><resize geometry="50%"/><write filename="x.png"/></image>`,
	} {
		writeFile(t, name, data)
	}
	return dir
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestText(t *testing.T) {
	tool(t, "")
	inputs(t)
	t.Setenv("TABLE", "Name Color\n-----\nred     srgb(255,0,0)      SVG \nOver")
	for _, tc := range []struct {
		call provider.Call
		want string
	}{
		{newCall(t, "convert", flags{"dry-run": "true"}, "a.pgm", "x.png"), `Would write "x.png": 4 x 2 px, frames 1, 9 B.`},
		{newCall(t, "convert", nil, "a.pgm", "x.png"), `Wrote "x.png": 4 x 2 px, frames 1, 9 B.`},
		{newCall(t, "stream", flags{"dry-run": "true"}, "a.pgm", "x.raw"), `Would write the pixels to "x.raw": 4 x 2 px, 24 B.`},
		{newCall(t, "stream", nil, "a.pgm", "x.raw"), `Wrote the pixels to "x.raw": 4 x 2 px, 24 B.`},
		{newCall(t, "identify", nil, "a.pgm"), `"a.pgm": pnm, 4 x 2 px, frames 1, 8-bit, colors 8, 4 B.`},
		{newCall(t, "compare", nil, "a.pgm", "b.pgm"), "The pixels are identical (RMSE)."},
		{newCall(t, "find", nil, "a.pgm", "b.pgm"), "Found at 0,0: 4 x 2 px."},
		{newCall(t, "benchmark", flags{"iterations": "3"}, "a.pgm"), "Threads 1: 3 in 2 s, 1.5 per second.\nThreads 2: 3 in 1.2 s, 2.5 per second."},
		{newCall(t, "list", nil, "color"), "red: srgb(255,0,0)"},
		{newCall(t, "list", nil, "compose"), "Over"},
	} {
		var stdout bytes.Buffer
		tc.call.JSON, tc.call.Stdout = false, &stdout
		if v, _ := run(t, tc.call); v.Exit != 0 || strings.TrimSpace(stdout.String()) != tc.want {
			t.Errorf("%s: %+v %q", tc.call.Path, v, stdout.String())
		}
	}
}

func TestSearch(t *testing.T) {
	tool(t, "")
	inputs(t)
	t.Setenv("PLACE", "0,2")
	v, data := run(t, newCall(t, "find", nil, "a.pgm", "b.pgm"))
	if _, placed := data["x"]; v.Exit != 0 || data["found"] != false || data["exact"] != false || placed {
		t.Errorf("a place outside the image: %+v %v", v, data)
	}
}
