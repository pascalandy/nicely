package client

import (
	"regexp"
	"slices"
	"strings"
)

// splits matches a value that mlr would split into several options, such as -xI into -x and -I.
// The option -I writes over the input, so no such value may reach mlr (sources/miller-review-runs.txt).
var splits = regexp.MustCompile(`^-[0-9]*[A-Za-z][A-Za-z0-9]+$|^-[0-9]+[A-Za-z]$`)

// hyphen protects a pattern or a replacement. Miller reads \x2d as a hyphen, and a first hyphen as an option.
func hyphen(value string) string {
	if rest, found := strings.CutPrefix(value, "-"); found {
		return `\x2d` + rest
	}
	return value
}

// KeepText is the last step of a chain from a flat format to JSON or YAML. mlr writes +1418 as 1418 there, and 0xff as 255.
// The step makes a text of each such number that no verb changed.
const KeepText = `for (k,v in $*) { if (is_numeric(v) && (v . "") =~ "^([+]|-?0[xXbBoO])") { $[k] = v . "" } }`

// keepText puts the step at the end, or before a verb that writes files itself.
func (p plan) keepText(to string, own, verb []string) []string {
	if p.Verb.Aux || nested(p.from) || !nested(to) && (own == nil || !nested(p.to)) {
		return verb
	}
	if own != nil {
		return append([]string{"put", KeepText, "then"}, verb...)
	}
	return append(verb, "then", "put", KeepText)
}

// separated lists the formats whose separator --output-delimiter changes. Miller ignores it, or fails, for the others.
var separated = []string{"csv", "csvlite", "tsvlite", "dkvp", "dkvpx", "nidx"}

var separatorNames = map[string]string{"comma": ",", "semicolon": ";", "pipe": "|", "tab": "\t", "space": " ", "colon": ":"}

// separator gives the text between two fields that the call asks for, or an empty text.
// Miller takes one ASCII character for csv, and reads more names and escapes than this table.
func (p plan) separator() (string, error) {
	own := p.Flags["output-delimiter"]
	if own == "" {
		return "", nil
	}
	text, named := separatorNames[own]
	if !named {
		text = own
	}
	if !slices.Contains(separated, p.to) || len(text) != 1 || text[0] > '\x7f' || strings.Contains("\"=\\\n\r", text) {
		return "", usage("output_delimiter", own)
	}
	return text, nil
}

// checkSeparators refuses an option that Miller would ignore in the format of the output.
func (p plan) checkSeparators() error {
	if end := p.Flags["line-ending"]; end != "" && !slices.Contains([]string{"csv", "csvlite", "tsv", "tsvlite"}, p.to) {
		return usage("line_ending", end)
	}
	_, err := p.separator()
	return err
}
