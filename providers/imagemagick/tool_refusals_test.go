package imagemagick

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/imagemagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestScriptRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	want := contract.Verdict{Lead: client.CodeScriptInvalid, Exit: contract.ExitUsage}
	for verb, scripts := range map[string][]string{
		"script": {
			"a.pgm ( +clone -write x.png", "a.pgm ) -write x.png", "a.pgm ) ( -write x.png",
			"", "# only a note\n", "a.pgm\n", "a.pgm -draw 'image over 0,0 0,0 b.pgm' -write x.png\n", "a.pgm -write\n", "a.pgm -resize 5q -write x.png\n", "a.pgm -fuzz 5 -write x.png\n",
			"a.pgm -write x.svg\n", "'a.pgm -write x.png\n", "a.pgm -write x.png\\", "'' -write x.png\n", "-read '' -write x.png\n", "a.pgm -delete 0 -write x.png\n", "{ a.pgm -write x.png }\n", "a.pgm -script b\n", "a.pgm \x00 -write x.png\n", "\xff -write x.png\n",
		},
		"conjure": {
			"", "text", "<image>", "<!DOCTYPE x><image/>", "<image/><image/>", `<image><write filename="x.png"/></image>`, `<image><read filename="a.pgm"/></image>`,
			`<image size="1x1"><read filename="a.pgm"/><write filename="x.png"/></image>`, `<image><read filename="a.pgm" x="1"/><write filename="x.png"/></image>`,
			`<image><read filename="a.pgm"/><read filename="b.pgm"/><write filename="x.png"/></image>`, `<image><read filename="a.pgm"/><resize geometry="junk"/><write filename="x.png"/></image>`,
			`<image><read filename="a.pgm"/><resize/><write filename="x.png"/></image>`, `<image><read filename="a.pgm"/><profile name="b.pgm"/><write filename="x.png"/></image>`,
			`<image><read filename="a.pgm"/>text<write filename="x.png"/></image>`, `<image><read filename="a.pgm"/><write filename="x.svg"/></image>`,
			`<group><image><read filename="a.pgm"/></image><write filename="x.gif"/></group>`,
		},
	} {
		for _, text := range scripts {
			path := writeFile(t, filepath.Join(dir, "bad"), text)
			t.Run(verb+" "+text, func(t *testing.T) {
				refuses(t, newCall(t, verb, nil, path), want, dir)
			})
		}
	}
}

func TestToolRefusals(t *testing.T) {
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	const drawing = `[ "$1" = identify ] || `
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"color":     {drawing + "echo 'magick: unrecognized color `x'\"'\"' @ warning/color.c' >&2", usage},
		"crop":      {drawing + `echo 'magick: geometry does not contain image @ warning/transform.c' >&2`, usage},
		"no pixel":  {drawing + `{ echo 'magick: negative or zero image size @ error/resize.c' >&2; exit 1; }`, usage},
		"no image":  {drawing + "{ echo 'magick: no images found for operation `-flop @ error/operation.c' >&2; exit 1; }", usage},
		"no write":  {drawing + `{ echo 'magick: no images for write @ error/operation.c' >&2; exit 1; }`, usage},
		"encoder":   {drawing + `echo 'magick: no encode delegate for this image format @ warning/constitute.c' >&2`, usage},
		"decoder":   {`echo 'identify: no decode delegate for this image format @ error/constitute.c' >&2; exit 1`, usage},
		"strip":     {drawing + `{ echo 'magick: x265 encoder could not be opened with the given parameters (9.5001) @ error/heic.c' >&2; exit 1; }`, usage},
		"unknown":   {drawing + `{ echo 'magick: Out of luck.' >&2; exit 1; }`, failed},
		"warning":   {drawing + `echo 'magick: Something odd.' >&2`, failed},
		"no file":   {drawing + `exit 0`, failed},
		"drift":     {`case "$*" in *MIFF:*) [ "$1" = identify ] && { echo other; exit 0; };; esac`, failed},
		"no frames": {`case "$*" in *MIFF:*) [ "$1" = identify ] && exit 0;; esac`, failed},
		"cut":       {`case "$*" in *PNG:*) [ "$1" = identify ] && { echo 'identify: unexpected end-of-file.' >&2; exit 1; };; esac`, failed},
		"leak":      {`case "$line" in *" PNG:"*) echo "$HOME" > "${line##*@}"; for last; do :; done; echo "$HOME" > "${last#*:}"; exit 0;; esac`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := inputs(t)
			refuses(t, newCall(t, "convert", flags{"force": "true"}, "a.pgm", "old.png"), tc.want, dir)
		})
	}
	tool(t, `[ "$1" = identify ] || { echo odd; echo odd >&2; exit 0; }`)
	dir := inputs(t)
	ab := []string{"a.pgm", "b.pgm"}
	for _, tc := range []struct {
		name  string
		flags flags
		args  []string
	}{
		{"compare", nil, ab},
		{"find", nil, ab},
		{"benchmark", flags{"iterations": "1"}, ab[:1]},
		{"list", nil, []string{"color"}},
		{"difference", nil, []string{"a.pgm", "b.pgm", "x.png"}},
		{"conjure", nil, []string{"a.msl"}},
		{"stream", nil, []string{"a.pgm", "x.raw"}},
	} {
		refuses(t, newCall(t, tc.name, tc.flags, tc.args...), failed, dir)
	}
	tool(t, `[ "$1" != stream ] || { for last; do :; done; echo short > "$last"; exit 0; }`)
	refuses(t, newCall(t, "stream", nil, "a.pgm", "x.raw"), failed, dir)
}

// TestPageSizes gives a result with two pages of different sizes, which only a TIFF file can hold.
func TestPageSizes(t *testing.T) {
	tool(t, `case "$line" in identify*MIFF:*) for w in 4 8; do echo "MIFF|$w|2|8|8|Undefined|75|$SIG|sRGB|0"; done; exit 0;; esac`)
	dir := inputs(t)
	writeFile(t, "pages.txt", "a.pgm b.pgm -write x.gif\n")
	want := contract.Verdict{Lead: client.CodeSizeMismatch, Exit: contract.ExitUsage}
	refuses(t, newCall(t, "convert", nil, "a.pgm", "x.webp"), want, dir)
	refuses(t, newCall(t, "mogrify", flags{"output-dir": ".", "format": "gif"}, "a.pgm"), want, dir)
	refuses(t, newCall(t, "script", nil, "pages.txt"), want, dir)
}

func TestHarmlessWarning(t *testing.T) {
	const missing = "unable to access configure file `colors.xml' @ warning/configure.c/GetConfigureOptions/722."
	inputs(t)
	t.Setenv("CONFIG", "magick: "+missing)
	for _, script := range []string{"echo 'magick: iCCP: too short `x @ warning/png.c/MagickPNGWarningHandler/1534.' >&2", `echo "$CONFIG" >&2`} {
		tool(t, script)
		if v, _ := run(t, newCall(t, "convert", flags{"force": "true"}, "a.pgm", "x.png")); v.Exit != 0 {
			t.Errorf("%s: %+v", script, v)
		}
	}
	tool(t, `[ "$1" != compare ] || { for last; do :; done; echo 'P2 image' > "${last#*:}"; echo "16384 (0.25)$CONFIG" >&2; exit 1; }`)
	if v, _ := run(t, newCall(t, "difference", nil, "a.pgm", "b.pgm", "z.png")); v.Exit != 0 {
		t.Errorf("a number before the text: %+v", v)
	}
	tool(t, `[ "$1" = identify ] || { echo "$CONFIG" >&2; echo 'magick: unrecognized color `+"`"+`x @ warning/color.c' >&2; }`)
	if v, _ := run(t, newCall(t, "convert", nil, "a.pgm", "y.png")); v.Lead != contract.UsageInvalid {
		t.Errorf("an unknown color passed: %+v", v)
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := inputs(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for name, args := range map[string][]string{
		"convert": {"a.pgm", "x.png"}, "difference": {"a.pgm", "b.pgm", "x.png"}, "composite": {"a.pgm", "b.pgm", "x.png"}, "montage": {"x.png", "a.pgm"},
		"script": {"jobs.txt"}, "stream": {"a.pgm", "x.raw"}, "find": {"a.pgm", "b.pgm"}, "conjure": {"a.msl"}, "identify": {"a.pgm"}, "compare": {"a.pgm", "b.pgm"}, "list": {"color"},
	} {
		refuses(t, newCall(t, name, nil, args...), want, dir)
	}
	refuses(t, newCall(t, "create", flags{"size": "2x2"}, "x.png"), want, dir)
	refuses(t, newCall(t, "split", flags{"by": "frames", "output-dir": "."}, "two.gif"), want, dir)
	refuses(t, newCall(t, "combine", flags{"mode": "row"}, "x.png", "a.pgm", "b.pgm"), want, dir)
	refuses(t, newCall(t, "mogrify", flags{"output-dir": ".", "format": "png"}, "a.pgm"), want, dir)
	refuses(t, newCall(t, "benchmark", flags{"iterations": "1"}, "a.pgm"), want, dir)
}
