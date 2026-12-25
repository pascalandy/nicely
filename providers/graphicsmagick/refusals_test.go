package graphicsmagick

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/graphicsmagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	if err := os.Symlink("a.pgm", "alias.png"); err != nil {
		t.Fatal(err)
	}
	usage, image, size := contract.UsageInvalid, client.CodeImageInvalid, client.CodeSizeMismatch
	ab := []string{"a.pgm", "b.pgm"}
	for name, tc := range map[string]struct {
		verb  string
		flags flags
		args  []string
		code  contract.Code
	}{
		"missing input":      {"convert", nil, []string{"none.png", "x.png"}, usage},
		"folder input":       {"identify", nil, []string{"."}, usage},
		"text input":         {"convert", nil, []string{"text.png", "x.png"}, image},
		"cut input":          {"convert", nil, []string{"cut.pgm", "x.png"}, image},
		"cut identify":       {"identify", nil, []string{"a.pgm", "cut.pgm"}, image},
		"extension":          {"convert", nil, []string{"a.pgm", "x.svg"}, usage},
		"no folder":          {"convert", nil, []string{"a.pgm", "none/x.png"}, usage},
		"input as output":    {"convert", flags{"force": "true"}, []string{"a.pgm", "a.pgm"}, usage},
		"link to input":      {"convert", flags{"force": "true"}, []string{"a.pgm", "alias.png"}, usage},
		"occupied":           {"convert", nil, []string{"a.pgm", "old.png"}, contract.ConfirmationRequired},
		"in place":           {"mogrify", flags{"in-place": "true"}, ab, contract.ConfirmationRequired},
		"no place":           {"mogrify", nil, ab, usage},
		"two places":         {"mogrify", flags{"output-dir": ".", "in-place": "true", "force": "true"}, ab, usage},
		"format in place":    {"mogrify", flags{"in-place": "true", "format": "png", "force": "true"}, ab, usage},
		"same name twice":    {"mogrify", flags{"output-dir": ".", "format": "png"}, []string{"a.pgm", dir + "/a.pgm"}, usage},
		"resize":             {"convert", flags{"resize": "50" + "%%"}, []string{"a.pgm", "x.png"}, usage},
		"wide resize":        {"convert", flags{"resize": "32769x1"}, []string{"a.pgm", "x.png"}, usage},
		"zero resize":        {"convert", flags{"resize": "0x5"}, []string{"a.pgm", "x.png"}, usage},
		"lone x":             {"convert", flags{"resize": "x"}, []string{"a.pgm", "x.png"}, usage},
		"empty resize":       {"convert", flags{"resize": "!"}, []string{"a.pgm", "x.png"}, usage},
		"crop size":          {"convert", flags{"crop": "5x5"}, []string{"a.pgm", "x.png"}, usage},
		"rotate":             {"convert", flags{"rotate": "NaN"}, []string{"a.pgm", "x.png"}, usage},
		"blur":               {"convert", flags{"blur": "1x0"}, []string{"a.pgm", "x.png"}, usage},
		"gamma":              {"convert", flags{"gamma": "0"}, []string{"a.pgm", "x.png"}, usage},
		"modulate":           {"convert", flags{"modulate": "1,2,3,4"}, []string{"a.pgm", "x.png"}, usage},
		"file as color":      {"convert", flags{"border": "1x1", "border-color": "@a.pgm"}, []string{"a.pgm", "x.png"}, usage},
		"unused setting":     {"convert", flags{"gravity": "Center"}, []string{"a.pgm", "x.png"}, usage},
		"quality":            {"convert", flags{"quality": "101"}, []string{"a.pgm", "x.png"}, usage},
		"depth":              {"convert", flags{"depth": "7"}, []string{"a.pgm", "x.png"}, usage},
		"colors":             {"convert", flags{"colors": "0"}, []string{"a.pgm", "x.png"}, usage},
		"border":             {"convert", flags{"border": "3"}, []string{"a.pgm", "x.png"}, usage},
		"extent":             {"convert", flags{"extent": "0x3"}, []string{"a.pgm", "x.png"}, usage},
		"interlace":          {"convert", flags{"interlace": "x"}, []string{"a.pgm", "x.png"}, usage},
		"frame":              {"convert", flags{"frame": "2"}, []string{"two.gif", "x.png"}, usage},
		"one image":          {"combine", flags{"mode": "row"}, []string{"x.png", "a.pgm"}, usage},
		"mode":               {"combine", flags{"mode": "x"}, []string{"x.png", "a.pgm", "b.pgm"}, usage},
		"steps":              {"combine", flags{"mode": "morph"}, []string{"x.gif", "a.pgm", "b.pgm"}, usage},
		"steps elsewhere":    {"combine", flags{"mode": "row", "steps": "2"}, []string{"x.png", "a.pgm", "b.pgm"}, usage},
		"loop of TIFF":       {"combine", flags{"mode": "sequence", "loop": "2"}, []string{"x.tiff", "a.pgm", "b.pgm"}, usage},
		"delay":              {"combine", flags{"mode": "sequence", "delay": "65536"}, []string{"x.gif", "a.pgm", "b.pgm"}, usage},
		"GIF sizes":          {"combine", flags{"mode": "sequence"}, []string{"x.gif", "a.pgm", "wide.pgm"}, size},
		"average sizes":      {"combine", flags{"mode": "average"}, []string{"x.png", "a.pgm", "wide.pgm"}, size},
		"difference sizes":   {"difference", nil, []string{"a.pgm", "wide.pgm", "x.png"}, size},
		"style":              {"difference", flags{"highlight-style": "x"}, []string{"a.pgm", "b.pgm", "x.png"}, usage},
		"animated overlay":   {"composite", nil, []string{"two.gif", "a.pgm", "x.png"}, usage},
		"mask size":          {"composite", flags{"mask": "wide.pgm"}, []string{"a.pgm", "b.pgm", "x.png"}, size},
		"compose":            {"composite", flags{"compose": "x"}, []string{"a.pgm", "b.pgm", "x.png"}, usage},
		"offset":             {"composite", flags{"offset": "1x1"}, []string{"a.pgm", "b.pgm", "x.png"}, usage},
		"dissolve":           {"composite", flags{"dissolve": "101"}, []string{"a.pgm", "b.pgm", "x.png"}, usage},
		"tile":               {"montage", flags{"tile": "2"}, []string{"x.png", "a.pgm"}, usage},
		"geometry":           {"montage", flags{"geometry": "x5"}, []string{"x.png", "a.pgm"}, usage},
		"arrangement":        {"montage", flags{"arrangement": "x"}, []string{"x.png", "a.pgm"}, usage},
		"compare sizes":      {"compare", nil, []string{"a.pgm", "wide.pgm"}, size},
		"metric":             {"compare", flags{"metric": "x"}, ab, usage},
		"limit":              {"compare", flags{"maximum-error": "2"}, ab, usage},
		"limit of PSNR":      {"compare", flags{"metric": "PSNR", "maximum-error": "1"}, ab, usage},
		"no repetition":      {"benchmark", nil, []string{"a.pgm"}, usage},
		"long duration":      {"benchmark", flags{"duration": "61"}, []string{"a.pgm"}, usage},
		"list":               {"list", nil, []string{"x"}, usage},
		"conjured animation": {"conjure", nil, []string{writeFile(t, dir+"/two.msl", `<image><read filename="two.gif"/><write filename="x.png"/></image>`)}, usage},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.verb, tc.flags, tc.args...)
			refuses(t, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}
