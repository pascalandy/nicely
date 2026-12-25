package client

import (
	"context"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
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

// limit names the texts that a format without quotes cannot hold in a value or in a field name.
// Each one comes from a file that Miller could not read again, or read in another way (sources/miller-format-runs.txt).
type limit struct {
	values, names []string
	// edges is true when the format drops a space at the start or the end of a value.
	edges bool
	// empty is true when the format drops an empty value.
	empty bool
}

// between stands for the text between two fields, which --output-delimiter can change.
const between = "between"

// limits leaves out csv, json, jsonl, yaml and dkvpx, which hold any text.
// The formats pprint, box and markdown are for people, so only a line break counts there.
var limits = map[string]limit{
	"csvlite":  {values: []string{between, "\n", "\r"}, names: []string{between, "\n", "\r"}},
	"tsv":      {names: []string{"\t", "\n", "\r", `\`}},
	"tsvlite":  {values: []string{between, "\n", "\r"}, names: []string{between, "\n", "\r"}},
	"dkvp":     {values: []string{between, "\n", "\r"}, names: []string{between, "=", "\n", "\r"}},
	"nidx":     {values: []string{between, "\t", "\n", "\r"}, empty: true},
	"xtab":     {values: []string{"\n", "\r"}, names: []string{" ", "\n", "\r"}, edges: true},
	"pprint":   {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"box":      {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"markdown": {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"dcf":      {values: []string{"\n", "\r"}, names: []string{":", " ", "\n", "\r"}, edges: true},
	"recutils": {names: []string{":", " ", "\n", "\r"}},
	"asv":      {values: []string{"\x1f", "\x1e"}, names: []string{"\x1f", "\x1e"}},
	"usv":      {values: []string{"\u241f", "\u241e"}, names: []string{"\u241f", "\u241e"}},
}

var betweenFields = map[string]string{"csvlite": ",", "tsvlite": "\t", "dkvp": ",", "nidx": " "}

var separatorNames = map[string]string{"comma": ",", "semicolon": ";", "pipe": "|", "tab": "\t", "space": " ", "colon": ":"}

// literal writes a text as a string of the Miller language.
var literal = strings.NewReplacer("\x1f", `\x1f`, "\x1e", `\x1e`, `\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`, "\r", `\r`)

// misfit gives a step that prints a line when a value or a name would break the output, and tells if the format needs it.
func (p plan) misfit() (string, bool) {
	limit, needed := limits[p.to]
	if !needed || p.Verb.Aux {
		return "", false
	}
	separator := betweenFields[p.to]
	if own := p.Flags["output-delimiter"]; own != "" {
		separator = own
		if named, ok := separatorNames[own]; ok {
			separator = named
		}
	}
	var tests []string
	add := func(subject string, texts []string) {
		for _, text := range texts {
			if text == between {
				text = separator
			}
			tests = append(tests, "index("+subject+`, "`+literal.Replace(text)+`") > 0`)
		}
	}
	add(`v . ""`, limit.values)
	add("k", limit.names)
	if limit.edges {
		tests = append(tests, `strlen(strip(v . "")) < strlen(v . "")`)
	}
	if limit.empty {
		tests = append(tests, `v . "" == ""`)
	}
	return "for (k,v in $*) { if (" + strings.Join(tests, " || ") + ") { @bad = 1 } } end { if (is_present(@bad)) { emit @bad } }", true
}

// guarded writes the file with tee, and reads the same records for a value that the format cannot hold.
func (c Client) guarded(ctx context.Context, call provider.Call, p plan, stage, misfit string) error {
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return err
	}
	args := append(p.args(p.to, nil), "then", "flatten", "then", "tee")
	args = append(append(args, formatOption("o", p.to)...), stage, "then", "put", "-q", misfit)
	return c.fits(ctx, call, p, args)
}

// checkValues reads the inputs of tee and split, which write their files themselves.
func (c Client) checkValues(ctx context.Context, call provider.Call, p plan) error {
	misfit, needed := p.misfit()
	if !needed {
		return nil
	}
	same := p
	same.Verb, same.words = Verb{Name: "cat"}, words{main: p.words.main}
	return c.fits(ctx, call, p, append(same.args(p.to, nil), "then", "flatten", "then", "put", "-q", misfit))
}

func (c Client) fits(ctx context.Context, call provider.Call, p plan, args []string) error {
	end, err := c.exec(ctx, call, c.program(args, p.input(), nil))
	if err != nil {
		return err
	}
	if err := p.ended(end); err != nil {
		return err
	}
	if len(end.Stdout) > 0 {
		return &Error{Code: CodeUnsupportedValue, Detail: p.to}
	}
	return nil
}
