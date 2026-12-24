package client

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
)

// Mode selects one operation of jq.
type Mode int

const (
	Query Mode = iota
	Transform
	Text
	Build
	Lines
	Stream
	Seq
	Check
)

// modeFlags holds the flags that each mode always passes.
var modeFlags = map[Mode][]string{
	Query: {"-c"}, Transform: nil, Text: {"-r"}, Build: {"-n"}, Lines: {"-c", "-R"},
	Stream: {"-c", "--stream"}, Seq: {"-c", "--seq"}, Check: {"-c", "-e"},
}

// Request describes one run of a filter. Each variable is a name=value pair.
type Request struct {
	Mode   Mode
	Filter string
	Inputs []string
	Output string
	Force  bool
	DryRun bool

	Slurp, Compact, Tab, SortKeys, ASCII, NUL, KeepErrors bool
	// Indent holds 1 to 7, or is empty for the default of jq.
	Indent string
	// Library is a folder of modules.
	Library string

	Text, JSON, JSONFiles, TextFiles []string
}

// variable is one parsed name=value pair.
type variable struct{ flag, name, value string }

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// variables parses each pair. jq keeps the first of two equal names, so a repeat is refused.
func (r Request) variables() ([]variable, error) {
	var vars []variable
	seen := map[string]bool{}
	for _, group := range []struct {
		flag  string
		pairs []string
	}{{"--arg", r.Text}, {"--argjson", r.JSON}, {"--slurpfile", r.JSONFiles}, {"--rawfile", r.TextFiles}} {
		for _, pair := range group.pairs {
			name, value, found := strings.Cut(pair, "=")
			switch {
			case !found || !variableName.MatchString(name):
				return nil, &UsageError{Hint: "variable", Detail: pair}
			case seen[name]:
				return nil, &UsageError{Hint: "variable_repeat", Detail: name}
			case group.flag == "--argjson" && !json.Valid([]byte(value)):
				return nil, &UsageError{Hint: "variable_json", Detail: pair}
			}
			seen[name] = true
			vars = append(vars, variable{group.flag, name, value})
		}
	}
	return vars, nil
}

// args builds the call. The filter follows "--", so jq never reads it as a flag.
func (r Request) args(vars []variable) ([]string, error) {
	args := append([]string{"-M"}, modeFlags[r.Mode]...)
	for _, s := range []struct {
		on   bool
		flag string
	}{
		{r.Slurp, "-s"},
		{r.Compact, "-c"},
		{r.Tab, "--tab"},
		{r.SortKeys, "-S"},
		{r.ASCII, "-a"},
		{r.NUL, "--raw-output0"},
		{r.KeepErrors, "--stream-errors"},
	} {
		if s.on {
			args = append(args, s.flag)
		}
	}
	if r.Indent != "" {
		n, err := strconv.Atoi(r.Indent)
		if err != nil || n < 1 || n > 7 {
			return nil, &UsageError{Hint: "indent", Detail: r.Indent}
		}
		args = append(args, "--indent", strconv.Itoa(n))
	}
	if r.Library != "" {
		info, err := os.Stat(r.Library)
		if err != nil || !info.IsDir() {
			return nil, &UsageError{Hint: "library", Detail: r.Library}
		}
		args = append(args, "-L", platform.FileArg(r.Library))
	}
	for _, v := range vars {
		args = append(args, v.flag, v.name, v.value)
	}
	args = append(args, "--", r.Filter)
	for _, input := range r.Inputs {
		args = append(args, platform.FileArg(input))
	}
	return args, nil
}

// files lists each file that the call reads.
func (r Request) files(vars []variable) []string {
	files := slices.Clone(r.Inputs)
	for _, v := range vars {
		if v.flag == "--slurpfile" || v.flag == "--rawfile" {
			files = append(files, v.value)
		}
	}
	return files
}

// isClientError reports whether err already has a type of this package.
func isClientError(err error) bool {
	var (
		wrapped    *WrapOutcomeError
		input      *InvalidInputError
		filter     *InvalidFilterError
		failed     *FilterFailedError
		empty      *EmptyOutputError
		unexpected *RuntimeError
	)
	return errors.As(err, &wrapped) || errors.As(err, &input) || errors.As(err, &filter) ||
		errors.As(err, &failed) || errors.As(err, &empty) || errors.As(err, &unexpected)
}
