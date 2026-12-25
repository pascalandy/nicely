package graphicsmagick

import (
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/graphicsmagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestScriptRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	want := contract.Verdict{Lead: client.CodeScriptInvalid, Exit: contract.ExitUsage}
	for verb, scripts := range map[string][]string{
		"batch": {
			"", "# only a note\n", "mogrify a.pgm\n", "convert a.pgm -write y.png x.png\n", "convert a.pgm -resize x.png\n", "convert a.pgm -resize 5q x.png\n",
			"convert x.png\n", "convert a.pgm x.svg\n", "convert 'a.pgm x.png\n", "convert a.pgm x.png\\", "convert '' x.png\n", "composite a.pgm x.png\n", "convert a.pgm \x00 x.png\n", "convert \xff x.png\n",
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
		"color":     {drawing + `{ echo 'gm convert: Unrecognized color (x).' >&2; exit 1; }`, usage},
		"crop":      {drawing + `{ echo 'gm convert: geometry does not contain image (unable to crop image).' >&2; exit 1; }`, usage},
		"crop side": {drawing + `{ echo 'gm convert: geometry dimensions are zero (unable to crop image).' >&2; exit 1; }`, usage},
		"no pixel":  {drawing + `{ echo 'gm convert: unable to resize image (Non-zero width and height required).' >&2; exit 1; }`, usage},
		"no sample": {drawing + `{ echo 'gm conjure: unable to resize image (Negative or zero image size).' >&2; exit 1; }`, usage},
		"one image": {drawing + `echo 'gm convert: Image sequence is required (unable to average image).' >&2`, usage},
		"radius":    {drawing + `echo 'gm convert: Unable to sharpen image (image smaller than radius).' >&2`, usage},
		"unknown":   {drawing + `{ echo 'gm convert: Out of luck.' >&2; exit 1; }`, failed},
		"warning":   {drawing + `echo 'gm convert: Something odd.' >&2`, failed},
		"no file":   {drawing + `exit 0`, failed},
		"drift":     {`case "$*" in *MIFF:*) [ "$1" = identify ] && { echo other; exit 0; };; esac`, failed},
		"no frames": {`case "$*" in *MIFF:*) [ "$1" = identify ] && exit 0;; esac`, failed},
		"cut":       {`case "$*" in *PNG:*) [ "$1" = identify ] && { echo 'gm identify: Read Exception (x).' >&2; exit 1; };; esac`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := inputs(t)
			refuses(t, newCall(t, "convert", flags{"force": "true"}, "a.pgm", "old.png"), tc.want, dir)
		})
	}
	tool(t, drawing+`echo 'gm convert: unable to average image sequence (image widths or heights differ).' >&2`)
	combine := newCall(t, "combine", flags{"mode": "average"}, "x.png", "a.pgm", "b.pgm")
	refuses(t, combine, contract.Verdict{Lead: client.CodeSizeMismatch, Exit: contract.ExitUsage}, inputs(t))
	tool(t, `[ "$1" = identify ] || { echo odd; exit 0; }`)
	dir := inputs(t)
	for name, f := range map[string]flags{"compare": nil, "benchmark": {"iterations": "1"}, "time": nil, "list": nil} {
		args := map[string][]string{"compare": {"a.pgm", "b.pgm"}, "list": {"color"}}[name]
		if args == nil {
			args = []string{"a.pgm"}
		}
		refuses(t, newCall(t, name, f, args...), failed, dir)
	}
}

func TestHarmlessWarning(t *testing.T) {
	for _, text := range []string{"iCCP: too short (x).", "Invalid background palette index (x)."} {
		tool(t, `echo 'gm convert: `+text+`' >&2`)
		inputs(t)
		if v, _ := run(t, newCall(t, "convert", nil, "a.pgm", "x.png")); v.Exit != 0 {
			t.Errorf("%s: %+v", text, v)
		}
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := inputs(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for name, args := range map[string][]string{
		"convert": {"a.pgm", "x.png"}, "difference": {"a.pgm", "b.pgm", "x.png"}, "composite": {"a.pgm", "b.pgm", "x.png"}, "montage": {"x.png", "a.pgm"},
		"batch": {"jobs.txt"}, "conjure": {"a.msl"}, "identify": {"a.pgm"}, "compare": {"a.pgm", "b.pgm"}, "time": {"a.pgm"}, "list": {"color"},
	} {
		refuses(t, newCall(t, name, nil, args...), want, dir)
	}
	refuses(t, newCall(t, "combine", flags{"mode": "row"}, "x.png", "a.pgm", "b.pgm"), want, dir)
	refuses(t, newCall(t, "mogrify", flags{"output-dir": ".", "format": "png"}, "a.pgm"), want, dir)
	refuses(t, newCall(t, "benchmark", flags{"iterations": "1"}, "a.pgm"), want, dir)
}
