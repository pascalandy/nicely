// Package client wraps Miller behind bounded verbs, typed errors, and safe file publication.
package client

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Verb describes one verb of Miller, or one of its small tools.
// Each flag is a line: the name of the flag of ncly, then the words that Miller gets, where %s is the value.
// A first word main puts the words before the verb, and last puts them after every other option.
type Verb struct {
	Name string
	// Args counts the arguments before the input files, such as an expression.
	Args  int
	Aux   bool
	Flags []string
}

// Verbs lists every verb.
func Verbs() []Verb { return slices.Concat(verbsFirst, verbsSecond, verbsThird) }

// Request describes one call. Args holds the arguments before the input files.
type Request struct {
	Verb   Verb
	Args   []string
	Inputs []string
	Flags  map[string]string
	Lists  map[string][]string
	Output string
	Force  bool
	DryRun bool
}

// words holds the parts of one call of Miller, in their order.
type words struct{ main, verb, last []string }

// sortOrders maps the orders of --by to the options of the verb sort.
var sortOrders = map[string]string{
	"lexical": "-f", "lexical-desc": "-r", "casefold": "-c", "casefold-desc": "-cr",
	"numeric": "-nf", "numeric-desc": "-nr", "natural": "-t", "natural-desc": "-tr",
}

// sortKey splits field:order. A field name can hold a colon when an order follows it.
func sortKey(value string) ([]string, error) {
	field, order := value, "lexical"
	if i := strings.LastIndex(value, ":"); i >= 0 {
		field, order = value[:i], value[i+1:]
	}
	option, ok := sortOrders[order]
	if !ok || field == "" {
		return nil, usage("sort", value)
	}
	return []string{option, field}, nil
}

var definition = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// options turns the flags of the call into the words of Miller. It knows only the flags of the table.
func (r Request) options() (words, error) {
	var w words
	for _, line := range r.Verb.Flags {
		parts := strings.Fields(line)
		name, tokens := parts[0], parts[1:]
		values := r.Lists[name]
		if value, ok := r.Flags[name]; ok {
			values = append(slices.Clone(values), value)
		}
		for _, value := range values {
			if err := w.add(name, tokens, value); err != nil {
				return w, err
			}
		}
	}
	if r.Verb.Name == "step" && r.Flags["weights"] == "" && slices.Contains(strings.Split(r.Flags["steppers"], ","), "ewma") {
		// mlr 6.25.0 drops ewma without a weight, although its help promises 0.5.
		w.verb = append(w.verb, "-d", "0.5")
	}
	return w, nil
}

func (w *words) add(name string, tokens []string, value string) error {
	target := &w.verb
	switch tokens[0] {
	case "-":
		return nil
	case "sort":
		key, err := sortKey(value)
		if err == nil && splits.MatchString(key[1]) {
			err = usage("split", value)
		}
		w.verb = append(w.verb, key...)
		return err
	case "main":
		// mlr never splits a value after an equals sign.
		target, tokens = &w.main, []string{strings.Join(tokens[1:], "=")}
	case "last":
		if strings.HasPrefix(value, "-") {
			return usage("dash", value)
		}
		target, tokens = &w.last, tokens[1:]
	}
	if !slices.ContainsFunc(tokens, func(t string) bool { return strings.Contains(t, "%s") }) {
		if value == "true" {
			*target = append(*target, tokens...)
		}
		return nil
	}
	switch name {
	case "define":
		if !definition.MatchString(value) {
			return usage("define", value)
		}
	case "left", "template-file":
		value = fileArg(value)
	}
	for _, token := range tokens {
		word := strings.ReplaceAll(token, "%s", value)
		if word != token && splits.MatchString(word) {
			return usage("split", value)
		}
		*target = append(*target, word)
	}
	return nil
}

// scheme matches the start of a path that Miller would fetch over the network.
var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:/`)

// fileArg protects a path that Miller could read as an option or as a URL.
func fileArg(path string) string {
	if scheme.MatchString(path) {
		return "./" + path
	}
	return platform.FileArg(path)
}

// files lists each file that the call reads.
func (r Request) files() []string {
	files := slices.Clone(r.Inputs)
	for _, name := range []string{"left", "template-file"} {
		if path := r.Flags[name]; path != "" {
			files = append(files, path)
		}
	}
	return files
}

// extensions maps the end of a file name to its format.
var extensions = map[string]string{
	".csv": "csv", ".tsv": "tsv", ".json": "json", ".jsonl": "jsonl", ".ndjson": "jsonl", ".yaml": "yaml", ".yml": "yaml",
	".dkvp": "dkvp", ".nidx": "nidx", ".xtab": "xtab", ".pprint": "pprint", ".md": "markdown", ".rec": "recutils", ".asv": "asv", ".usv": "usv",
}

// format reads the format from a file name, below the extension of a compressed file.
func format(path string) string {
	return extensions[filepath.Ext(strings.TrimSuffix(path, compressedExt(path)))]
}

// formats returns the input format and the output format of the call.
func (r Request) formats() (from, to string, err error) {
	from, to = r.Flags["from"], r.Flags["to"]
	if from == "" && len(r.Inputs) > 0 {
		from = format(r.Inputs[0])
		for _, path := range r.Inputs[1:] {
			if format(path) != from {
				return "", "", usage("format", path)
			}
		}
	}
	if len(r.Inputs) == 0 {
		from = "csv"
	}
	if from == "" {
		return "", "", usage("format", r.Inputs[0])
	}
	if to == "" {
		to = format(r.Output)
	}
	if to == "" {
		to = from
	}
	for _, name := range []string{from, to} {
		if !slices.Contains(knownFormats, name) {
			return "", "", usage("format", name)
		}
	}
	return from, to, nil
}

// knownFormats lists the values of --from and --to. The manifest repeats them for ncly miller cat.
var knownFormats = strings.Fields("csv csvlite tsv tsvlite json jsonl yaml dkvp dkvpx nidx xtab pprint box markdown dcf recutils asv usv")

// formatOption selects a format for the main input or output, or for the verbs join, split and tee.
// mlr knows dkvpx only in the long form.
func formatOption(side, name string) []string {
	if name == "dkvpx" {
		return []string{"-" + side, name}
	}
	return []string{"--" + side + name}
}

// nested tells if a format can hold values inside values.
func nested(format string) bool { return slices.Contains([]string{"json", "jsonl", "yaml"}, format) }
