package main

import (
	"slices"
	"strings"
	"testing"
)

// The manifest gives an operand a name but no file type, so these lists hold the reviewed names.
// A word of fileWords marks a file or folder anywhere in a hyphenated name.
var fileWords = strings.Fields(`
	archive audio compared config database destination dir directory document file filename files first folder
	geojson image input inputs journal ledger left local log logo model notebook other output path paths pdf photo
	reference repository right schema script second source sources sums video
`)

var plainNames = strings.Fields(`
	a account action amount argument attribute b backend base bytes camera case cells choice chunks code codec
	codecs color column columns container count date days definition degrees description device digits dimension
	duration effect encoder end entry expression ext extension extensions filter find flags format function glob
	group header hertz id index investment json kbps kind lang langs layout layouts length level level-action
	level-method levels lightness limit line lines list lufs mailbox member method metric milliseconds mode
	modules moment mount-point name names number option options order pair part pattern percent period pixels
	plugins posting profile profit-loss property query range rate ratio reader ref regex replacement report
	reports resource rf row seconds selector setting size spec speed sql start stats style table tag template term
	text theme thresholds time title track type unit value values word words writer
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
}

// fileOperand reports whether a command reads a named file, and each operand name that nobody has reviewed.
func fileOperand(provider string, c fileCommand) (file bool, unknown []string) {
	named := func(name string) bool {
		return slices.ContainsFunc(strings.Split(name, "-"), func(part string) bool { return slices.Contains(fileWords, part) })
	}
	note := func(name string) {
		if own, ok := ownOperands[provider+" "+name]; ok {
			file = file || own
		} else if named(name) {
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
