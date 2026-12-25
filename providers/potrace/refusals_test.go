package potrace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/potrace/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := t.TempDir()
	ring, two := bitmap(t, dir, "ring"), bitmap(t, dir, "two")
	for _, name := range []string{"old.svg", "old.pdf", "old.pgm"} {
		writeFile(t, filepath.Join(dir, name), "old")
	}
	if err := os.Symlink(ring, filepath.Join(dir, "alias.svg")); err != nil {
		t.Fatal(err)
	}
	type flags = map[string]string
	for name, tc := range map[string]struct {
		verb, input, output string
		flags               flags
		code                contract.Code
	}{
		"missing input":      {"trace", "none.pbm", "x.svg", nil, contract.UsageInvalid},
		"folder input":       {"trace", ".", "x.svg", nil, contract.UsageInvalid},
		"extension":          {"trace", "ring.pbm", "x.png", nil, contract.UsageInvalid},
		"pages extension":    {"pages", "ring.pbm", "x.svg", nil, contract.UsageInvalid},
		"smooth extension":   {"smooth", "ring.pbm", "x.png", nil, contract.UsageInvalid},
		"unused color":       {"trace", "ring.pbm", "x.dxf", flags{"color": "ff0000"}, contract.UsageInvalid},
		"unused resolution":  {"trace", "ring.pbm", "x.geojson", flags{"resolution": "90"}, contract.UsageInvalid},
		"unused scale":       {"trace", "ring.pbm", "x.svg", flags{"scale": "2"}, contract.UsageInvalid},
		"unused precision":   {"trace", "ring.pbm", "x.dxf", flags{"precision": "20"}, contract.UsageInvalid},
		"unused compression": {"trace", "ring.pbm", "x.svg", flags{"compression": "none"}, contract.UsageInvalid},
		"level 3 of PDF":     {"trace", "ring.pbm", "x.pdf", flags{"compression": "level3"}, contract.UsageInvalid},
		"curves of XFig":     {"pages", "ring.pbm", "x.fig", flags{"curve-tolerance": "1"}, contract.UsageInvalid},
		"opaque XFig":        {"pages", "ring.pbm", "x.fig", flags{"opaque": "true"}, contract.UsageInvalid},
		"two sizes":          {"trace", "ring.pbm", "x.svg", flags{"width": "5cm", "resolution": "90"}, contract.UsageInvalid},
		"flat and opaque":    {"trace", "ring.pbm", "x.svg", flags{"flat": "true", "opaque": "true"}, contract.UsageInvalid},
		"flat and fill":      {"trace", "ring.pbm", "x.svg", flags{"flat": "true", "fill-color": "ffffff"}, contract.UsageInvalid},
		"compression":        {"trace", "ring.pbm", "x.eps", flags{"compression": "zip"}, contract.UsageInvalid},
		"image page of XFig": {"pages", "ring.pbm", "x.fig", flags{"page-size": "image"}, contract.UsageInvalid},
		"flat and group":     {"trace", "ring.pbm", "x.svg", flags{"flat": "true", "group": "true"}, contract.UsageInvalid},
		"no curves to join":  {"trace", "ring.pbm", "x.svg", flags{"no-curve-optimization": "true", "curve-tolerance": "1"}, contract.UsageInvalid},
		"no unit":            {"trace", "ring.pbm", "x.svg", flags{"width": "5"}, contract.UsageInvalid},
		"unit of pixels":     {"trace", "ring.pbm", "x.dxf", flags{"width": "5cm"}, contract.UsageInvalid},
		"zero width":         {"trace", "ring.pbm", "x.svg", flags{"width": "0in"}, contract.UsageInvalid},
		"wide":               {"trace", "ring.pbm", "x.svg", flags{"width": "201in"}, contract.UsageInvalid},
		"negative margin":    {"trace", "ring.pbm", "x.svg", flags{"margin": "-1pt"}, contract.UsageInvalid},
		"NaN angle":          {"trace", "ring.pbm", "x.svg", flags{"rotate": "NaN"}, contract.UsageInvalid},
		"resolution":         {"trace", "ring.pbm", "x.svg", flags{"resolution": "0"}, contract.UsageInvalid},
		"scale":              {"smooth", "ring.pbm", "x.pgm", flags{"scale": "0"}, contract.UsageInvalid},
		"speckle":            {"trace", "ring.pbm", "x.svg", flags{"speckle": "-1"}, contract.UsageInvalid},
		"corner":             {"trace", "ring.pbm", "x.svg", flags{"corner": "3"}, contract.UsageInvalid},
		"tolerance":          {"trace", "ring.pbm", "x.svg", flags{"curve-tolerance": "-1"}, contract.UsageInvalid},
		"threshold":          {"trace", "ring.pbm", "x.svg", flags{"threshold": "1.1"}, contract.UsageInvalid},
		"precision":          {"trace", "ring.pbm", "x.svg", flags{"precision": "0"}, contract.UsageInvalid},
		"gamma":              {"smooth", "ring.pbm", "x.pgm", flags{"gamma": "0"}, contract.UsageInvalid},
		"color":              {"trace", "ring.pbm", "x.svg", flags{"color": "red"}, contract.UsageInvalid},
		"fill color":         {"trace", "ring.pbm", "x.svg", flags{"fill-color": "#ffffff"}, contract.UsageInvalid},
		"page size":          {"pages", "ring.pbm", "x.pdf", flags{"page-size": "a9"}, contract.UsageInvalid},
		"image page of PS":   {"pages", "ring.pbm", "x.ps", flags{"page-size": "image"}, contract.UsageInvalid},
		"page margin":        {"pages", "ring.pbm", "x.pdf", flags{"margin": "4.25in"}, contract.UsageInvalid},
		"too many pixels":    {"smooth", "ring.pbm", "x.pgm", flags{"width": "14400"}, contract.UsageInvalid},
		"cropped length":     {"smooth", "ring.pbm", "x.pgm", flags{"width": "100", "tight": "true"}, contract.UsageInvalid},
		"no folder":          {"trace", "ring.pbm", "none/x.svg", nil, contract.UsageInvalid},
		"folder output":      {"trace", "ring.pbm", "", flags{"format": "svg"}, contract.UsageInvalid},
		"input as output":    {"trace", "ring.pbm", "ring.pbm", flags{"format": "svg", "force": "true"}, contract.UsageInvalid},
		"link to input":      {"trace", "ring.pbm", "alias.svg", flags{"force": "true"}, contract.UsageInvalid},
		"occupied":           {"trace", "ring.pbm", "old.svg", nil, contract.ConfirmationRequired},
		"occupied pages":     {"pages", "ring.pbm", "old.pdf", nil, contract.ConfirmationRequired},
		"occupied smooth":    {"smooth", "ring.pbm", "old.pgm", nil, contract.ConfirmationRequired},
		"two images":         {"trace", "two.pbm", "x.svg", nil, client.CodeMultipleImages},
		"two gray images":    {"smooth", "two.pbm", "x.pgm", nil, client.CodeMultipleImages},
		"two XFig images":    {"pages", "two.pbm", "x.fig", nil, client.CodeMultipleImages},
	} {
		t.Run(name, func(t *testing.T) {
			args := []string{dir + "/" + tc.input, dir + "/" + tc.output}
			if tc.verb == "pages" {
				args[0], args[1] = args[1], args[0]
			}
			call := newCall(t, tc.verb, tc.flags, args...)
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	call := newCall(t, "pages", nil, filepath.Join(dir, "x.fig"), ring, two)
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, dir)
}

func TestToolRefusals(t *testing.T) {
	bad := contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage}
	failed := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	for name, tc := range map[string]struct {
		script string
		want   contract.Verdict
	}{
		"empty":     {`echo "potrace: $last: empty file" >&2; exit 2`, bad},
		"format":    {`echo "potrace: $last: file format not recognized" >&2; exit 2`, bad},
		"damaged":   {`echo "potrace: $last: file format error: invalid pbm file" >&2; exit 2`, bad},
		"truncated": {`echo "potrace: warning: $last: premature end of file" >&2`, bad},
		"trailing":  {`echo "potrace: $last: warning: junk at end of file" >&2`, bad},
		"unknown":   {`echo "potrace: $last: Cannot allocate memory" >&2; exit 2`, failed},
		"warning":   {`echo "potrace: something new" >&2`, failed},
		"silent":    {`exit 0`, failed},
		"drift":     {`echo '%PDF-2.0'; exit 0`, failed},
		"cut":       {`[ $type = plain ] || { /usr/bin/head -c 100 "$DATA/$name.$type"; exit 0; }`, failed},
		"other":     {`[ $type = plain ] || name=blob; [ $type = svg ] && type=eps`, failed},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script)
			dir := t.TempDir()
			ring := bitmap(t, dir, "ring")
			at := func(name string) string { return writeFile(t, filepath.Join(dir, name), "old") }
			force := map[string]string{"force": "true"}
			providertest.Refuses(t, Provider, newCall(t, "trace", force, ring, at("x.svg")), tc.want, dir)
			providertest.Refuses(t, Provider, newCall(t, "pages", force, at("x.pdf"), ring), tc.want, dir)
			providertest.Refuses(t, Provider, newCall(t, "smooth", force, ring, at("x.pgm")), tc.want, dir)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	ring := bitmap(t, dir, "ring")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for verb, args := range map[string]string{"trace": "ring.pbm x.svg", "pages": "x.pdf ring.pbm", "smooth": "ring.pbm x.pgm"} {
		var paths []string
		for name := range strings.FieldsSeq(args) {
			paths = append(paths, filepath.Join(filepath.Dir(ring), name))
		}
		providertest.Refuses(t, Provider, newCall(t, verb, nil, paths...), want, dir)
	}
}
