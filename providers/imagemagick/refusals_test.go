package imagemagick

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/imagemagick/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestRefusals(t *testing.T) {
	tool(t, "")
	dir := inputs(t)
	if err := os.Symlink("a.pgm", "alias.png"); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "part.gif", "GIF89a")
	writeFile(t, "part-1.png", "old")
	writeFile(t, "film.heic", "\x00\x00\x00\x18ftypisom")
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
		"no folder above":    {"convert", nil, []string{"a.pgm", "none/../x.png"}, usage},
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
		"stack sizes":        {"combine", flags{"mode": "stack"}, []string{"x.png", "a.pgm", "wide.pgm"}, size},
		"difference sizes":   {"difference", nil, []string{"a.pgm", "wide.pgm", "x.png"}, size},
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
		"sequence sizes":     {"combine", flags{"mode": "sequence"}, []string{"x.webp", "a.pgm", "wide.pgm"}, size},
		"two channels":       {"combine", flags{"mode": "channels"}, []string{"x.png", "a.pgm", "b.pgm"}, usage},
		"channel sizes":      {"combine", flags{"mode": "channels"}, []string{"x.png", "a.pgm", "b.pgm", "wide.pgm"}, size},
		"operator":           {"combine", flags{"mode": "row", "operator": "Max"}, []string{"x.png", "a.pgm", "b.pgm"}, usage},
		"split by":           {"split", flags{"by": "x", "output-dir": "."}, []string{"two.gif"}, usage},
		"split folder":       {"split", flags{"by": "frames"}, []string{"two.gif"}, usage},
		"split format":       {"split", flags{"by": "frames", "output-dir": ".", "format": "svg"}, []string{"two.gif"}, usage},
		"split animation":    {"split", flags{"by": "channels", "output-dir": "."}, []string{"two.gif"}, usage},
		"split occupied":     {"split", flags{"by": "frames", "output-dir": ".", "format": "png"}, []string{"part.gif"}, contract.ConfirmationRequired},
		"canvas size":        {"create", flags{"size": "3"}, []string{"x.png"}, usage},
		"canvas color":       {"create", flags{"size": "3x3", "color": "a:b"}, []string{"x.png"}, usage},
		"canvas end":         {"create", flags{"size": "3x3", "to": "@a"}, []string{"x.png"}, usage},
		"percent":            {"convert", flags{"threshold": "101"}, []string{"a.pgm", "x.png"}, usage},
		"level":              {"convert", flags{"level": "90%,10%"}, []string{"a.pgm", "x.png"}, usage},
		"contrast":           {"convert", flags{"brightness-contrast": "101x0"}, []string{"a.pgm", "x.png"}, usage},
		"posterize":          {"convert", flags{"posterize": "1"}, []string{"a.pgm", "x.png"}, usage},
		"unused fuzz":        {"convert", flags{"fuzz": "5", "trim": "false"}, []string{"a.pgm", "x.png"}, usage},
		"film":               {"convert", nil, []string{"film.heic", "x.png"}, image},
		"difference color":   {"difference", flags{"lowlight-color": "@a"}, []string{"a.pgm", "b.pgm", "x.png"}, usage},
		"pixel map":          {"stream", flags{"map": "x"}, []string{"a.pgm", "x.raw"}, usage},
		"pixel type":         {"stream", flags{"storage": "x"}, []string{"a.pgm", "x.raw"}, usage},
		"pixel region":       {"stream", flags{"region": "1x1"}, []string{"a.pgm", "x.raw"}, usage},
		"region outside":     {"stream", flags{"region": "2x2+3+0"}, []string{"a.pgm", "x.raw"}, usage},
		"empty region":       {"stream", flags{"region": "0x2+0+0"}, []string{"a.pgm", "x.raw"}, usage},
		"huge region":        {"stream", flags{"region": "99999999999999999999x2+0+0"}, []string{"a.pgm", "x.raw"}, usage},
		"pixel extension":    {"stream", nil, []string{"a.pgm", "x.png"}, usage},
		"pixels of frames":   {"stream", nil, []string{"two.gif", "x.raw"}, usage},
		"fuzz without AE":    {"compare", flags{"fuzz": "5"}, ab, usage},
		"large part":         {"find", nil, []string{"a.pgm", "wide.pgm"}, size},
		"find metric":        {"find", flags{"metric": "PSNR"}, ab, usage},
		"moving part":        {"find", nil, []string{"a.pgm", "two.gif"}, usage},
		"no repetition":      {"benchmark", nil, []string{"a.pgm"}, usage},
		"list":               {"list", nil, []string{"x"}, usage},
		"conjured animation": {"conjure", nil, []string{writeFile(t, dir+"/two.msl", `<image><read filename="two.gif"/><write filename="x.png"/></image>`)}, usage},
	} {
		t.Run(name, func(t *testing.T) {
			call := newCall(t, tc.verb, tc.flags, tc.args...)
			refuses(t, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
}
