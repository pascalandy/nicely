package librsvg

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/librsvg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>")
	writeFile(t, filepath.Join(dir, "s.css"), "rect{}")
	for _, name := range []string{"old.png", "old.pdf", "old.svg"} {
		writeFile(t, filepath.Join(dir, name), "old")
	}
	if err := os.Symlink(input, filepath.Join(dir, "alias.svg")); err != nil {
		t.Fatal(err)
	}
	usage := contract.UsageInvalid
	for name, tc := range map[string]struct {
		verb, input, output string
		flags               flags
		code                contract.Code
	}{
		"missing input":        {"render", "none.svg", "x.png", nil, usage},
		"folder input":         {"render", ".", "x.png", nil, usage},
		"extension":            {"render", "a.svg", "x.jpg", nil, usage},
		"pages extension":      {"pages", "a.svg", "x.png", nil, usage},
		"flatten extension":    {"flatten", "a.svg", "x.png", nil, usage},
		"format":               {"pages", "a.svg", "x.pdf", flags{"format": "png"}, usage},
		"percent":              {"render", "a.svg", "x.png", flags{"width": "50%"}, usage},
		"negative":             {"render", "a.svg", "x.png", flags{"height": "-5"}, usage},
		"zero":                 {"render", "a.svg", "x.png", flags{"width": "0"}, usage},
		"exponent":             {"render", "a.svg", "x.png", flags{"width": "1e3"}, usage},
		"wide image":           {"render", "a.svg", "x.png", flags{"width": "32768"}, usage},
		"wide image in units":  {"render", "a.svg", "x.png", flags{"width": "300in", "dpi": "300"}, usage},
		"long page":            {"pages", "a.svg", "x.pdf", flags{"width": "1000001"}, usage},
		"zoom":                 {"render", "a.svg", "x.png", flags{"zoom": "0"}, usage},
		"NaN zoom":             {"render", "a.svg", "x.png", flags{"x-zoom": "NaN"}, usage},
		"two zooms":            {"render", "a.svg", "x.png", flags{"zoom": "2", "y-zoom": "2"}, usage},
		"dpi":                  {"render", "a.svg", "x.png", flags{"dpi": "0"}, usage},
		"half a page":          {"render", "a.svg", "x.png", flags{"page-width": "10"}, usage},
		"top without page":     {"render", "a.svg", "x.png", flags{"top": "10"}, usage},
		"left without page":    {"render", "a.svg", "x.png", flags{"left": "10"}, usage},
		"current color":        {"render", "a.svg", "x.png", flags{"background-color": "CurrentColor"}, usage},
		"no stylesheet":        {"render", "a.svg", "x.png", flags{"stylesheet": "none.css"}, usage},
		"no folder":            {"render", "a.svg", "none/x.png", nil, usage},
		"folder output":        {"pages", "a.svg", "", flags{"format": "pdf"}, usage},
		"input as output":      {"flatten", "a.svg", "a.svg", flags{"force": "true"}, usage},
		"link to input":        {"flatten", "a.svg", "alias.svg", flags{"force": "true"}, usage},
		"stylesheet as output": {"pages", "a.svg", "s.css", flags{"format": "pdf", "force": "true", "stylesheet": dir + "/s.css"}, usage},
		"occupied":             {"render", "a.svg", "old.png", nil, contract.ConfirmationRequired},
		"occupied pages":       {"pages", "a.svg", "old.pdf", nil, contract.ConfirmationRequired},
		"occupied flatten":     {"flatten", "a.svg", "old.svg", nil, contract.ConfirmationRequired},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.verb, tc.flags, dir+"/"+tc.input, dir+"/"+tc.output)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"unreadable":          {`echo "Error reading SVG $1: XML parse error" >&2; exit 1`, bad},
		"no size":             {`echo "The SVG $1 has no dimensions" >&2; exit 1`, bad},
		"object":              {`echo "File $1 does not have an object with id x" >&2; exit 1`, contract.Verdict{Lead: client.CodeObjectMissing, Exit: contract.ExitUsage}},
		"missing":             {`echo 'could not load image "b.png": gone'`, contract.Verdict{Lead: client.CodeResourceMissing, Exit: contract.ExitUsage}},
		"scale":               {`echo "Error rendering SVG $1: rendering error: InvalidSize" >&2; exit 1`, usage},
		"lost text":           {`echo "Pango-WARNING: failed to create cairo scaled font, expect ugly output" >&2; exit 0`, usage},
		"lost text and error": {`echo "Pango-WARNING: failed to create cairo scaled font" >&2; echo "Error rendering SVG $1: rendering error: InvalidSize" >&2; exit 1`, usage},
		"language":            {`echo "error: invalid language tag: x" >&2; exit 1`, usage},
		"panic":               {`echo "thread 'main' panicked" >&2; exit 101`, failed},
		"no file":             {`exit 0`, failed},
		"empty":               {`: > "$out"; exit 0`, failed},
		"cut":                 {`/usr/bin/head -c 100 "$DATA/$name.$type.real" > "$out"; exit 0`, failed},
		"drift":               {`echo other > "$out"; exit 0`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			input := writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>")
			for verb, output := range map[string]string{"render": "x.png", "pages": "x.pdf", "flatten": "x.svg"} {
				old := writeFile(t, filepath.Join(dir, output), "old")
				providertest.Refuses(t, Provider, newCall(t, verb, flags{"force": "true"}, input, old), tc.want, dir)
			}
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.svg"), "<svg/>")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for verb, output := range map[string]string{"render": "x.png", "pages": "x.pdf", "flatten": "x.svg"} {
		providertest.Refuses(t, Provider, newCall(t, verb, nil, input, filepath.Join(dir, output)), want, dir)
	}
}
