package client

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/sdk/platform"
)

// options is a checked request: the arguments of the tool, and what they must leave in each chapter.
type options struct {
	args    []string
	styles  []string
	replace []replacement
}

type replacement struct{ find, with string }

func (o options) replaceArgs() []string {
	var args []string
	for _, r := range o.replace {
		args = append(args, "--replace="+r.find+"|"+r.with)
	}
	return args
}

// The classes of the style elements of an option, from sources/kepubify-source.txt and sources/kepubify-experiments.txt.
const (
	classCSS   = "kepubify-extracss"
	classOn    = "kepubify-hyphenate"
	classOff   = "kepubify-nohyphenate"
	styleStart = `<style type="text/css" class="`
)

// style returns the element that kepubify makes from a CSS text.
func style(css string) string {
	if strings.ContainsAny(css, "<&") {
		css = "/*<![CDATA[*/\n" + css + "\n/*]]>*/"
	}
	return styleStart + classCSS + `">` + css + "</style>"
}

// plainText accepts what an XML file can hold.
func plainText(text string) bool {
	return utf8.ValidString(text) && !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' || r == '\uFFFE' || r == '\uFFFF'
	})
}

func (r Request) prepare() (options, error) {
	var o options
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return o, invalid("input", "%s", err)
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return o, invalid("output", "%s", err)
	}
	name := strings.ToLower(filepath.Base(r.Output))
	if !strings.HasSuffix(name, ".kepub.epub") && !strings.HasSuffix(name, ".kepub") {
		return o, invalid("name", "the output is not named .kepub.epub or .kepub")
	}
	if r.Smarten {
		o.args = append(o.args, "--smarten-punctuation")
	}
	for _, css := range r.CSS {
		// kepubify writes ]]> as it is when the text has no < and no &, and the chapter is then no XML.
		if strings.TrimSpace(css) == "" || !plainText(css) || strings.Contains(css, "]]>") || strings.Contains(strings.ToLower(css), "</style") {
			return o, invalid("css", "refused CSS text")
		}
		o.args, o.styles = append(o.args, "--css="+css), append(o.styles, style(css))
	}
	switch r.Hyphenation {
	case "":
	case "on":
		o.args, o.styles = append(o.args, "--hyphenate"), append(o.styles, styleStart+classOn+`">`)
	case "off":
		o.args, o.styles = append(o.args, "--no-hyphenate"), append(o.styles, styleStart+classOff+`">`)
	default:
		return o, invalid("hyphenation", "unknown hyphenation %q", r.Hyphenation)
	}
	for _, text := range r.Replace {
		find, with, cut := strings.Cut(text, "|")
		if !cut || find == "" || !plainText(text) {
			return o, invalid("replace", "refused replacement %q", text)
		}
		o.replace = append(o.replace, replacement{find, with})
	}
	if r.Reprocess {
		o.args = append(o.args, "--reprocess-kepub")
	}
	var exists *OverwriteRequiredError
	if err := mapOutput(r.Output, r.output().Check()); errors.As(err, &exists) {
		return o, err
	} else if err != nil {
		return o, invalid("output", "%s", err)
	}
	// Split keeps a symlink followed by "..", as the publication does.
	folder, _ := filepath.Split(r.Output)
	if err := unix.Access(folder+".", unix.W_OK|unix.X_OK); err != nil {
		return o, invalid("output", "the output folder: %s", err)
	}
	return o, nil
}
