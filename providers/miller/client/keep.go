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

// separators gives the text between two fields in each format that writes a value without quotes.
// The other formats of the list hold any text but a line break.
var separators = map[string]string{"csvlite": ",", "dkvp": ",", "nidx": " ", "xtab": "", "pprint": "", "box": "", "markdown": ""}

var separatorNames = map[string]string{"comma": ",", "semicolon": ";", "pipe": "|", "tab": "\t", "space": " ", "colon": ":"}

// misfit gives a step that prints a line when a value would break the output, and tells if the format needs it.
func (p plan) misfit() (string, bool) {
	separator, needed := separators[p.to]
	if !needed || p.Verb.Aux {
		return "", false
	}
	if own := p.Flags["output-delimiter"]; own != "" && separator != "" {
		separator = own
		if named, ok := separatorNames[own]; ok {
			separator = named
		}
	}
	tests := []string{`index(v . "", "\n") > 0`, `index(v . "", "\r") > 0`}
	if separator != "" {
		quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`).Replace(separator)
		tests = append(tests, `index(v . "", "`+quoted+`") > 0`)
		if p.to == "nidx" {
			tests = append(tests, `v . "" == ""`)
		} else {
			tests = append(tests, `index(k, "`+quoted+`") > 0`)
		}
	}
	return "for (k,v in $*) { if (" + strings.Join(tests, " || ") + ") { @bad = 1 } } end { if (is_present(@bad)) { emit @bad } }", true
}

// guarded writes the file with tee, and reads the same records for a value that the format cannot hold.
func (c Client) guarded(ctx context.Context, call provider.Call, p plan, stage, misfit string) error {
	if err := os.WriteFile(stage, nil, 0o600); err != nil {
		return err
	}
	args := append(p.args(p.to, nil), "then", "flatten", "then", "tee", "--o"+p.to, stage, "then", "put", "-q", misfit)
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
