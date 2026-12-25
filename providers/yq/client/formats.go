package client

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// extensions maps a file extension to a format of yq. Unlike yq, the client never guesses YAML for another extension.
var extensions = map[string]string{
	".yaml": "yaml", ".yml": "yaml", ".kyaml": "kyaml", ".ky": "kyaml",
	".json": "json", ".jsonl": "json", ".ndjson": "json",
	".props": "props", ".properties": "props", ".csv": "csv", ".tsv": "tsv", ".xml": "xml",
	".toml": "toml", ".hcl": "hcl", ".tf": "hcl", ".tfvars": "hcl", ".lua": "lua", ".ini": "ini",
	".base64": "base64", ".uri": "uri",
	".sh": "shell",
}

// suffixes gives the extension of the files that a split writes.
var suffixes = map[string]string{
	"yaml": ".yaml", "kyaml": ".kyaml", "json": ".json", "props": ".properties", "csv": ".csv", "tsv": ".tsv",
	"xml": ".xml", "toml": ".toml", "hcl": ".hcl", "lua": ".lua", "ini": ".ini", "shell": ".sh",
}

// streams lists the formats that can hold several results in one file.
// yq joins several results in any other format too, and the file then repeats keys or headers.
var streams = map[string]bool{"yaml": true, "kyaml": true, "json": true}

func formatOf(path string) string { return extensions[strings.ToLower(filepath.Ext(path))] }

// source returns the format of the inputs. yq reads each file of one call in the format of the first.
func (r Request) source() (string, error) {
	if r.From != "" || len(r.Inputs) == 0 {
		return r.From, nil
	}
	format := formatOf(r.Inputs[0])
	for _, path := range r.Inputs {
		switch found := formatOf(path); {
		case found == "" || found == "shell":
			return "", &UsageError{Hint: "from", Detail: path}
		case found != format:
			return "", &UsageError{Hint: "same_format", Detail: path}
		}
	}
	return format, nil
}

func (r Request) target(fallback string) (string, error) {
	switch {
	case r.To != "":
		return r.To, nil
	case fallback != "":
		return fallback, nil
	}
	return "", &UsageError{Hint: "to", Detail: r.Output}
}

// Options tune how yq reads and writes a format. Each one belongs to the formats of its row in args.
type Options struct {
	Indent                                                     string
	Pretty, CompactSequence                                    bool
	CSVSeparator                                               string
	XMLAttributePrefix, XMLContentName                         string
	XMLSkipDirectives, XMLSkipProcInst                         bool
	PropertiesSeparator                                        string
	PropertiesBrackets, LuaUnquoted, LuaGlobals, INIKeepQuotes bool
	ShellSeparator                                             string
}

const maxIndent = 16

// args returns the flags of yq. It refuses an option that neither format uses, because yq ignores it in silence.
func (o Options) args(from, to string) ([]string, error) {
	var args []string
	for _, row := range []struct {
		on      bool
		name    string
		arg     string
		formats string
	}{
		{o.Pretty, "pretty", "-P", "yaml"},
		{o.CompactSequence, "compact-sequence", "-c", "yaml"},
		{o.CSVSeparator != "", "csv-separator", "--csv-separator=" + o.CSVSeparator, "csv"},
		{o.XMLAttributePrefix != "", "xml-attribute-prefix", "--xml-attribute-prefix=" + o.XMLAttributePrefix, "xml"},
		{o.XMLContentName != "", "xml-content-name", "--xml-content-name=" + o.XMLContentName, "xml"},
		{o.XMLSkipDirectives, "xml-skip-directives", "--xml-skip-directives", "xml"},
		{o.XMLSkipProcInst, "xml-skip-instructions", "--xml-skip-proc-inst", "xml"},
		{o.PropertiesSeparator != "", "properties-separator", "--properties-separator=" + o.PropertiesSeparator, "props"},
		{o.PropertiesBrackets, "properties-brackets", "--properties-array-brackets", "props"},
		{o.LuaUnquoted, "lua-unquoted", "--lua-unquoted", "lua"},
		{o.LuaGlobals, "lua-globals", "--lua-globals", "lua"},
		{o.INIKeepQuotes, "ini-keep-quotes", "--ini-preserve-quotes", "ini"},
		{o.ShellSeparator != "", "shell-separator", "--shell-key-separator=" + o.ShellSeparator, "shell"},
	} {
		if !row.on {
			continue
		}
		if row.formats != from && row.formats != to {
			return nil, &UsageError{Hint: "option_format", Detail: "--" + row.name}
		}
		args = append(args, row.arg)
	}
	if o.CSVSeparator != "" {
		c, size := utf8.DecodeRuneInString(o.CSVSeparator)
		if size != len(o.CSVSeparator) || c == utf8.RuneError || c == '"' || unicode.IsControl(c) {
			return nil, &UsageError{Hint: "csv_separator", Detail: o.CSVSeparator}
		}
	}
	if strings.Trim(o.PropertiesSeparator, " \t:=") != "" || o.PropertiesSeparator != "" && !strings.ContainsAny(o.PropertiesSeparator, ":=") {
		return nil, &UsageError{Hint: "properties_separator", Detail: o.PropertiesSeparator}
	}
	if strings.ContainsFunc(o.ShellSeparator, func(c rune) bool {
		return c != '_' && (c > unicode.MaxASCII || !unicode.IsLetter(c) && !unicode.IsDigit(c))
	}) {
		return nil, &UsageError{Hint: "shell_separator", Detail: o.ShellSeparator}
	}
	if o.Indent != "" {
		n, err := strconv.Atoi(o.Indent)
		if err != nil || n < 0 || n > maxIndent {
			return nil, &UsageError{Hint: "indent", Detail: o.Indent}
		}
		args = append(args, "-I"+strconv.Itoa(n))
	}
	return args, nil
}
