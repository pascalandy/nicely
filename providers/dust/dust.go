// Package dust measures the disk space of local folders with dust through Nicely.
package dust

import (
	"context"
	"embed"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pascalandy/nicely/providers/dust/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the dust commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"dust measure": sizes(client.DiskUsage),
		"dust files":   sizes(client.OnlyFiles),
		"dust folders": sizes(client.OnlyDirs),
		"dust count":   handleCount,
		"dust types":   handleTypes,
		"dust times":   handleTimes,
	},
}

const (
	defaultLimit = 50
	maxLimit     = 100_000
)

type fields = map[string]any

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if errors.As(err, &typed) {
		return provider.Fail(call, typed.Code, "dust.error."+typed.Reason, "dust.hint."+typed.Reason, fields{"Value": provider.Display(typed.Value)})
	}
	return provider.Fail(call, contract.Runtime, "dust.error.runtime", "dust.hint.runtime", nil)
}

var (
	switches = []string{"apparent-size", "dereference-links", "limit-filesystem", "ignore-hidden"}
	days     = []string{"mtime", "atime", "ctime"}
	lists    = []string{"filter", "invert-filter", "ignore-directory", "collapse"}
	dayRange = regexp.MustCompile(`^[+-]?[0-9]{1,6}$`)
)

// query reads the paths and the flags, which the commands share.
func query(call provider.Call) (client.Query, error) {
	q := client.Query{Paths: call.Args, Limit: defaultLimit, IgnoreFile: call.Flags["ignore-all-in-file"], ListFile: call.Flags["files-from"]}
	if list, given := call.Flags["files0-from"]; given {
		q.ListFile, q.NulList = list, true
	}
	for _, name := range []string{"ignore-all-in-file", "files-from", "files0-from"} {
		if value, given := call.Flags[name]; given && value == "" {
			return q, client.Usage("empty_value", "--"+name)
		}
	}
	for _, name := range switches {
		if call.Flags[name] == "true" {
			q.Switches = append(q.Switches, name)
		}
	}
	if value, given := call.Flags["number-of-lines"]; given {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > maxLimit {
			return q, client.Usage("number_of_lines", value)
		}
		q.Limit = n
	}
	if value, given := call.Flags["depth"]; given {
		n, err := strconv.ParseUint(value, 10, 31)
		if err != nil {
			return q, client.Usage("depth", value)
		}
		q.Values = append(q.Values, [2]string{"depth", strconv.FormatUint(n, 10)})
	}
	if value, given := call.Flags["min-size"]; given {
		q.Values = append(q.Values, [2]string{"min-size", value})
	}
	for _, name := range days {
		if value, given := call.Flags[name]; given {
			if !dayRange.MatchString(value) {
				return q, client.Usage("days", value)
			}
			q.Values = append(q.Values, [2]string{name, value})
		}
	}
	for _, name := range lists {
		for _, value := range call.Lists[name] {
			if value == "" {
				return q, client.Usage("empty_value", "--"+name)
			}
			q.Values = append(q.Values, [2]string{name, value})
		}
	}
	return q, nil
}

func measure(ctx context.Context, call provider.Call, op client.Operation) (client.Report, error) {
	q, err := query(call)
	if err != nil {
		return client.Report{}, err
	}
	return client.Client{Manifest: manifest}.Measure(ctx, call, q, op)
}

// line keeps a printable path whole, and quotes one that could change the terminal.
func line(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}

func printRow(call provider.Call, depth int, value, name string) {
	provider.PrintLine(call, strings.Repeat("  ", max(depth-1, 0))+value+"  "+line(name))
}

// report prints the limits of a measure, and returns them as data.
func report(call provider.Call, r client.Report) fields {
	if r.LimitReached {
		provider.PrintLine(call, call.Printer.T("dust.text.limit_reached"))
	}
	if r.NonUTF8 > 0 {
		provider.PrintLine(call, call.Printer.T("dust.text.non_utf8", fields{"Count": r.NonUTF8}))
	}
	if len(r.Problems) > 0 {
		provider.PrintLine(call, call.Printer.T("dust.text.incomplete"))
		for _, problem := range r.Problems {
			provider.PrintLine(call, line(problem))
		}
	}
	return fields{
		"count": len(r.Entries), "limit_reached": r.LimitReached, "non_utf8": r.NonUTF8,
		"complete": len(r.Problems) == 0, "problems": r.Problems,
	}
}

func sizes(op client.Operation) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		r, err := measure(ctx, call, op)
		if err != nil {
			return mapError(call, err)
		}
		entries := make([]fields, 0, len(r.Entries))
		for _, e := range r.Entries {
			printRow(call, e.Depth, call.Printer.Size(e.Value), e.Name)
			entries = append(entries, fields{"path": e.Name, "depth": e.Depth, "size_bytes": e.Value})
		}
		provider.PrintLine(call, call.Printer.T("dust.text.total_size", fields{"Size": call.Printer.Size(r.Total), "Root": line(r.Root)}))
		data := report(call, r)
		data["root"], data["total_bytes"], data["entries"] = r.Root, r.Total, entries
		return contract.Outcome{Data: data}
	}
}

func handleCount(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := measure(ctx, call, client.FileCount)
	if err != nil {
		return mapError(call, err)
	}
	entries := make([]fields, 0, len(r.Entries))
	for _, e := range r.Entries {
		printRow(call, e.Depth, strconv.FormatInt(e.Value, 10), e.Name)
		entries = append(entries, fields{"path": e.Name, "depth": e.Depth, "files": e.Value})
	}
	provider.PrintLine(call, call.Printer.T("dust.text.total_files", fields{"Count": r.Total, "Root": line(r.Root)}))
	data := report(call, r)
	data["root"], data["total_files"], data["entries"] = r.Root, r.Total, entries
	return contract.Outcome{Data: data}
}

func handleTypes(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := measure(ctx, call, client.FileTypes)
	if err != nil {
		return mapError(call, err)
	}
	entries := make([]fields, 0, len(r.Entries))
	for _, e := range r.Entries {
		printRow(call, e.Depth, call.Printer.Size(e.Value), e.Name)
		entries = append(entries, fields{"type": e.Name, "size_bytes": e.Value})
	}
	provider.PrintLine(call, call.Printer.T("dust.text.total_types", fields{"Size": call.Printer.Size(r.Total)}))
	data := report(call, r)
	data["total_bytes"], data["others_bytes"], data["entries"] = r.Total, r.Others, entries
	return contract.Outcome{Data: data}
}

var timeKinds = map[string]string{"": "m", "modified": "m", "accessed": "a", "changed": "c"}

// newest names a time. dust gives 0 for a folder without a matching file.
func newest(value int64) string {
	if value == 0 {
		return ""
	}
	return time.Unix(value, 0).UTC().Format(time.RFC3339)
}

func handleTimes(ctx context.Context, call provider.Call) contract.Outcome {
	r, err := measure(ctx, call, client.NewestTime(timeKinds[call.Flags["time"]]))
	if err != nil {
		return mapError(call, err)
	}
	entries := make([]fields, 0, len(r.Entries))
	for _, e := range r.Entries {
		entry, text := fields{"path": e.Name, "depth": e.Depth}, "-"
		if at := newest(e.Value); at != "" {
			entry["newest"], text = at, at
		}
		printRow(call, e.Depth, text, e.Name)
		entries = append(entries, entry)
	}
	data := fields{}
	if at := newest(r.Total); at != "" {
		provider.PrintLine(call, call.Printer.T("dust.text.newest", fields{"Time": at, "Root": line(r.Root)}))
		data["newest"], data["newest_age_days"] = at, int64(time.Since(time.Unix(r.Total, 0))/(24*time.Hour))
	} else {
		provider.PrintLine(call, call.Printer.T("dust.text.no_time"))
	}
	for key, value := range report(call, r) {
		data[key] = value
	}
	data["root"], data["entries"] = r.Root, entries
	return contract.Outcome{Data: data}
}
