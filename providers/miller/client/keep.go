package client

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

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

// limit names what a format without quotes cannot hold in a value or in a field name.
// Each text and each form comes from a file that Miller could not read again, or read in another way (sources/miller-format-runs.txt).
type limit struct {
	values, names []string
	// valueForm and nameForm match a text that fails only at its start or at its end.
	valueForm, nameForm string
	// empty is true when the format drops an empty value.
	empty bool
}

// between stands for the text between two fields, which --output-delimiter can change.
const between = "between"

// blank matches each space that Miller cuts from the ends of a DCF name or value.
const blank = "[\\x09-\\x0d \u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]"

// limits leaves out csv, json, jsonl, yaml and dkvpx, which hold any text.
// The formats pprint, box and markdown are for people, so only a line break counts there.
var limits = map[string]limit{
	"csvlite":  {values: []string{between, "\n", "\r"}, names: []string{between, "\n", "\r"}},
	"tsv":      {names: []string{"\t", "\n", "\r", `\`}},
	"tsvlite":  {values: []string{between, "\n", "\r"}, names: []string{between, "\n", "\r"}},
	"dkvp":     {values: []string{between, "\n", "\r"}, names: []string{between, "=", "\n", "\r"}},
	"nidx":     {values: []string{between, "\t", "\n", "\r"}, empty: true},
	"xtab":     {values: []string{"\n", "\r"}, names: []string{" ", "\n", "\r"}, valueForm: "^ "},
	"pprint":   {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"box":      {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"markdown": {values: []string{"\n", "\r"}, names: []string{"\n", "\r"}},
	"dcf":      {values: []string{"\n", "\r"}, names: []string{":", " ", "\n", "\r"}, valueForm: "^" + blank + "|" + blank + "$", nameForm: "^#|^" + blank + "|" + blank + "$"},
	"recutils": {names: []string{":", " ", "\n", "\r"}, valueForm: `^\n|[\r\\](\n|$)`, nameForm: `^[+]`},
	"asv":      {values: []string{"\x1f", "\x1e"}, names: []string{"\x1f", "\x1e"}},
	"usv":      {values: []string{"\u241f", "\u241e"}, names: []string{"\u241f", "\u241e"}},
}

// betweenFields lists the formats whose separator --output-delimiter changes. Miller ignores it, or fails, for the others.
var betweenFields = map[string]string{"csv": ",", "csvlite": ",", "tsvlite": "\t", "dkvp": ",", "dkvpx": ",", "nidx": " "}

var separatorNames = map[string]string{"comma": ",", "semicolon": ";", "pipe": "|", "tab": "\t", "space": " ", "colon": ":"}

// separator gives the text between two fields of the output.
// Miller knows more names and escapes than this table, and the guard would then look for another text than Miller writes.
func (p plan) separator() (string, error) {
	own := p.Flags["output-delimiter"]
	normal, changes := betweenFields[p.to]
	if own == "" {
		return normal, nil
	}
	text, named := separatorNames[own]
	if !named {
		text = own
	}
	if !changes || utf8.RuneCountInString(text) != 1 || strings.ContainsAny(text, "\"=\\\n\r") {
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

// literal writes a text as a string of the Miller language.
var literal = strings.NewReplacer("\x1f", `\x1f`, "\x1e", `\x1e`, `\`, `\\`, `"`, `\"`, "\t", `\t`, "\n", `\n`, "\r", `\r`)

// misfit gives a step that prints a line when a value or a name would break the output, and tells if the format needs it.
func (p plan) misfit() (string, bool) {
	limit, needed := limits[p.to]
	if !needed || p.Verb.Aux {
		return "", false
	}
	separator, _ := p.separator() // resolve refused a wrong one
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
	if limit.valueForm != "" {
		tests = append(tests, `v . "" =~ "`+limit.valueForm+`"`)
	}
	if limit.nameForm != "" {
		tests = append(tests, `k =~ "`+limit.nameForm+`"`)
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
	// A format option after tee would reset --ofs and --ors for some formats.
	return c.fits(ctx, call, p, append(p.args(p.to, nil), "then", "flatten", "then", "tee", stage, "then", "put", "-q", misfit))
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
