package main

import (
	"slices"
	"strings"
	"testing"
)

// The manifest gives an operand a name but no file type, so these lists hold the reviewed names.
// A word of fileWords marks a file or folder anywhere in a hyphenated name.
var fileWords = strings.Fields(`
	archive audio config database destination dir directory document file filename files folder geojson image
	input inputs journal ledger log logo model notebook output path paths pdf photo repository schema script
	source sources sums video wheelhouse
`)

// A name in fileNames marks a file only as the whole name, since --first-page counts pages.
var fileNames = strings.Fields("binary card compared first left local other project reference right second target")

var plainNames = strings.Fields(`
	a account action amount argument attribute b backend base bytes camera case cells choice chunks code codec
	codecs color column columns container count date days definition degrees description device digits dimension
	duration effect encoder end engine entry expression ext extension extensions filter find flags format
	function glob group header hertz id index investment json kbps kind lang langs layout layouts length level
	level-action level-method levels lightness limit line lines list lufs mailbox member method metric
	milliseconds mode modules moment mount-point name names number object option options order package pair part
	pattern percent period pixels plugins posting profile profit-loss property query range rate ratio reader ref
	regex replacement report reports resource rf row seconds selector setting size spec speed sql stage start
	stats style table tag template term text theme thresholds time title track type unit value values word words
	writer
`)

// ownOperands holds names whose meaning in one provider differs from the lists above.
var ownOperands = map[string]bool{
	"clamav list":           true,
	"detox names":           true,
	"himalaya root":         true,
	"imagemagick part":      true,
	"khal root":             true,
	"mediainfo template":    true,
	"pandoc filename":       false,
	"taskwarrior reference": false,
	"todoman task":          true,
	"units target":          false,
	"uv state":              true,
	"watson project":        false,
}

// fileOperand reports whether a command reads a named file, and each operand name that nobody has reviewed.
func fileOperand(provider string, c fileCommand) (file bool, unknown []string) {
	named := func(name string) bool {
		return slices.ContainsFunc(strings.Split(name, "-"), func(part string) bool { return slices.Contains(fileWords, part) })
	}
	note := func(name string) {
		if own, ok := ownOperands[provider+" "+name]; ok {
			file = file || own
		} else if named(name) || slices.Contains(fileNames, name) {
			file = true
		} else if !slices.Contains(plainNames, name) {
			unknown = append(unknown, name)
		}
	}
	for _, a := range c.Args {
		note(a.Name)
	}
	for _, f := range c.Flags {
		if f.Value != "" {
			note(f.Value)
			file = file || named(f.Name)
		}
	}
	return file, unknown
}

func TestFileOperand(t *testing.T) {
	type named = struct{ Name string }
	for _, tc := range []struct {
		provider, arg string
		file          bool
		unknown       int
	}{
		{"hledger", "journal", true, 0},
		{"demo", "json-file", true, 0},
		{"demo", "color", false, 0},
		{"demo", "first", true, 0},
		{"demo", "target", true, 0},
		{"units", "target", false, 0},
		{"gdal", "reference", true, 0},
		{"taskwarrior", "reference", false, 0},
		{"demo", "unreviewed", false, 1},
	} {
		file, unknown := fileOperand(tc.provider, fileCommand{Args: []named{{tc.arg}}})
		if file != tc.file || len(unknown) != tc.unknown {
			t.Errorf("%s %s: file=%t, unknown=%v", tc.provider, tc.arg, file, unknown)
		}
	}
}

func TestFlagWordsStayExact(t *testing.T) {
	type flag = struct{ Name, Value string }
	for name, want := range map[string]bool{"first-page": false, "config": true} {
		if file, unknown := fileOperand("demo", fileCommand{Flags: []flag{{name, "number"}}}); file != want || len(unknown) != 0 {
			t.Errorf("--%s number: file=%t, unknown=%v", name, file, unknown)
		}
	}
}
