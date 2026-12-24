// Package fd finds local files and folders with fd through Nicely.
package fd

import (
	"context"
	"embed"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/fd/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the fd commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"fd find":       handleFind,
		"fd exists":     handleExists,
		"fd list":       handleList,
		"fd format":     handleFormat,
		"fd exec":       handleExec,
		"fd exec-batch": handleExecBatch,
	},
}

const (
	defaultLimit = 1000
	maxLimit     = 100_000
)

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if errors.As(err, &typed) {
		return provider.Fail(call, typed.Code, "fd.error."+typed.Reason, "fd.hint."+typed.Reason, fields{"Value": provider.Display(typed.Value)})
	}
	return provider.Fail(call, contract.Runtime, "fd.error.runtime", "fd.hint.runtime", nil)
}

func invalid(reason, value string) error {
	return &client.Error{Code: contract.UsageInvalid, Reason: reason, Value: value}
}

var (
	switches = []string{"hidden", "no-ignore", "glob", "fixed-strings", "exact", "case-sensitive", "ignore-case", "full-path", "follow"}
	options  = []string{"size", "changed-within", "changed-before"}
	lists    = []string{"type", "extension", "exclude"}
)

// query reads the filters, which every command shares.
func query(call provider.Call, pattern string, paths []string) (client.Query, error) {
	q := client.Query{Pattern: pattern, Paths: paths}
	for _, name := range switches {
		if call.Flags[name] == "true" {
			q.Switches = append(q.Switches, name)
		}
	}
	for _, name := range []string{"max-depth", "min-depth"} {
		if value, given := call.Flags[name]; given {
			if n, err := strconv.ParseUint(value, 10, 31); err != nil {
				return q, invalid("depth", value)
			} else {
				q.Values = append(q.Values, [2]string{name, strconv.FormatUint(n, 10)})
			}
		}
	}
	for _, name := range options {
		if value, given := call.Flags[name]; given {
			q.Values = append(q.Values, [2]string{name, value})
		}
	}
	for _, name := range lists {
		for _, value := range call.Lists[name] {
			if value == "" {
				return q, invalid("empty_value", "--"+name)
			}
			q.Values = append(q.Values, [2]string{name, value})
		}
	}
	return q, nil
}

func limit(call provider.Call) (int, error) {
	value, given := call.Flags["max-results"]
	if !given {
		return defaultLimit, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > maxLimit {
		return 0, invalid("max_results", value)
	}
	return n, nil
}

// search reads the pattern and the paths from the positional arguments.
func search(call provider.Call) (client.Query, int, error) {
	pattern, paths := "", []string(nil)
	if len(call.Args) > 0 {
		pattern, paths = call.Args[0], call.Args[1:]
	}
	q, err := query(call, pattern, paths)
	if err != nil {
		return q, 0, err
	}
	n, err := limit(call)
	return q, n, err
}

// line keeps a printable path whole, and quotes one that could change the terminal.
func line(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}

func printLines(call provider.Call, values []string) {
	for _, value := range values {
		provider.PrintLine(call, line(value))
	}
}

// report prints the count and each limit of a search, and returns them as data.
func report(call provider.Call, found client.Found, count int) fields {
	provider.PrintLine(call, call.Printer.T("fd.text.count", fields{"Count": count}))
	if found.Truncated {
		provider.PrintLine(call, call.Printer.T("fd.text.truncated"))
	}
	if found.NonUTF8 > 0 {
		provider.PrintLine(call, call.Printer.T("fd.text.non_utf8", fields{"Count": found.NonUTF8}))
	}
	data := fields{"count": count, "truncated": found.Truncated, "non_utf8": found.NonUTF8}
	addErrors(call, data, found)
	return data
}

func addErrors(call provider.Call, data fields, found client.Found) {
	if found.SearchErrors > 0 {
		provider.PrintLine(call, call.Printer.T("fd.text.search_errors", fields{"Count": found.SearchErrors}))
		printLines(call, found.ErrorSamples)
	}
	data["search_errors"], data["search_error_samples"] = found.SearchErrors, found.ErrorSamples
}

func handleFind(ctx context.Context, call provider.Call) contract.Outcome {
	q, n, err := search(call)
	if err != nil {
		return mapError(call, err)
	}
	found, err := newClient().Search(ctx, call, q, n)
	if err != nil {
		return mapError(call, err)
	}
	printLines(call, found.Values)
	data := report(call, found, len(found.Values))
	data["matches"] = found.Values
	return contract.Outcome{Data: data}
}

func handleExists(ctx context.Context, call provider.Call) contract.Outcome {
	q, _, err := search(call)
	if err != nil {
		return mapError(call, err)
	}
	exists, found, err := newClient().Exists(ctx, call, q)
	if err != nil {
		return mapError(call, err)
	}
	text := "fd.text.not_found"
	if exists {
		text = "fd.text.found"
	}
	provider.PrintLine(call, call.Printer.T(text))
	data := fields{"found": exists}
	addErrors(call, data, found)
	return contract.Outcome{Data: data}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	q, n, err := search(call)
	if err != nil {
		return mapError(call, err)
	}
	entries, found, err := newClient().List(ctx, call, q, n)
	if err != nil {
		return mapError(call, err)
	}
	var total int64
	for _, entry := range entries {
		if entry.Type == "file" {
			total += entry.SizeBytes
		}
		text := strings.Join([]string{entry.Mode, call.Printer.Size(entry.SizeBytes), entry.Modified, line(entry.Path)}, "  ")
		if entry.Target != "" {
			text += " -> " + line(entry.Target)
		}
		provider.PrintLine(call, text)
	}
	data := report(call, found, len(entries))
	data["entries"], data["total_size_bytes"] = entries, total
	return contract.Outcome{Data: data}
}

func handleFormat(ctx context.Context, call provider.Call) contract.Outcome {
	q, n, err := search(call)
	if err != nil {
		return mapError(call, err)
	}
	found, err := newClient().Format(ctx, call, q, call.Flags["template"], n)
	if err != nil {
		return mapError(call, err)
	}
	printLines(call, found.Values)
	data := report(call, found, len(found.Values))
	data["lines"] = found.Values
	data["distinct"] = len(slices.Compact(slices.Clone(found.Values)))
	return contract.Outcome{Data: data}
}
