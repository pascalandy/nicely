// Package glances reads and saves the statistics of this machine with glances through Nicely.
package glances

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pascalandy/nicely/providers/glances/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the glances commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"glances read":        handleRead,
		"glances sample":      handleSample,
		"glances summary":     handleSummary,
		"glances modules":     handleModules,
		"glances export-csv":  func(ctx context.Context, call provider.Call) contract.Outcome { return export(ctx, call, "csv") },
		"glances export-json": func(ctx context.Context, call provider.Call) contract.Outcome { return export(ctx, call, "json") },
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if !errors.As(err, &typed) {
		return provider.Fail(call, contract.Runtime, "glances.error.runtime", "glances.hint.runtime", nil)
	}
	value := provider.Display(typed.Value)
	if typed.Code == contract.ConfirmationRequired {
		return provider.Fail(call, typed.Code, "confirm.required", "confirm.hint", fields{"Path": value})
	}
	return provider.Fail(call, typed.Code, "glances.error."+typed.Reason, "glances.hint."+typed.Reason, fields{"Value": value})
}

// number reads a whole number between two bounds. reason names the refusal.
func number(call provider.Call, flag, reason string, fallback, low, high int) (int, error) {
	value, given := call.Flags[flag]
	if !given {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, client.Usage(reason, value)
	}
	return n, nil
}

func interval(call provider.Call) (int, error) {
	return number(call, "interval", "interval", client.DefaultInterval, 1, client.MaxInterval)
}

// line keeps a printable text whole, and quotes one that could change the terminal.
func line(value string) string {
	if strings.ContainsFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return strconv.QuoteToGraphic(value)
	}
	return value
}

func note(call provider.Call, id string, names []string) {
	if len(names) > 0 {
		provider.PrintLine(call, call.Printer.T(id, fields{"Names": strings.Join(names, ", ")}))
	}
}

func handleRead(ctx context.Context, call provider.Call) contract.Outcome {
	seconds, err := interval(call)
	var got client.Snapshot
	if err == nil {
		got, err = newClient().Read(ctx, call, call.Args, seconds)
	}
	if err != nil {
		return mapError(call, err)
	}
	for _, name := range got.Plugins {
		printStats(call, name, got.Stats[name])
	}
	note(call, "glances.text.without_data", got.Empty)
	note(call, "glances.text.failed", got.Failed)
	return contract.Outcome{Data: fields{
		"plugins": got.Plugins, "plugin_count": len(got.Plugins), "stats": got.Stats, "interval_seconds": seconds,
		"without_data": got.Empty, "without_data_count": len(got.Empty), "failed": got.Failed, "complete": len(got.Failed) == 0,
	}}
}

// printStats prints one line per field of a plugin, or one line per item.
func printStats(call provider.Call, name string, stats json.RawMessage) {
	var values map[string]json.RawMessage
	if json.Unmarshal(stats, &values) == nil {
		for _, field := range slices.Sorted(maps.Keys(values)) {
			provider.PrintLine(call, name+"."+line(field)+"  "+line(string(values[field])))
		}
		return
	}
	var items []json.RawMessage
	if json.Unmarshal(stats, &items) == nil {
		for _, item := range items {
			provider.PrintLine(call, name+"  "+line(string(bytes.TrimSpace(item))))
		}
	}
}

func handleSample(ctx context.Context, call provider.Call) contract.Outcome {
	seconds, err := interval(call)
	samples := 0
	if err == nil {
		samples, err = number(call, "samples", "samples", 1, 1, client.MaxRepeats)
	}
	var got client.Table
	if err == nil {
		got, err = newClient().Sample(ctx, call, call.Args, seconds, samples)
	}
	if err != nil {
		return mapError(call, err)
	}
	for _, row := range slices.Concat([][]string{got.Columns}, got.Rows) {
		shown := make([]string, len(row))
		for i, value := range row {
			shown[i] = line(value)
		}
		provider.PrintLine(call, strings.Join(shown, "  "))
	}
	note(call, "glances.text.without_data", got.Empty)
	return contract.Outcome{Data: fields{
		"columns": got.Columns, "column_count": len(got.Columns), "rows": got.Rows, "row_count": len(got.Rows),
		"interval_seconds": seconds, "without_data": got.Empty, "without_data_count": len(got.Empty),
	}}
}

func handleSummary(ctx context.Context, call provider.Call) contract.Outcome {
	path, custom := call.Flags["template"]
	text, err := newClient().Summary(ctx, call, path, custom)
	if err != nil {
		return mapError(call, err)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	for _, shown := range lines {
		provider.PrintLine(call, shown)
	}
	return contract.Outcome{Data: fields{"text": text, "line_count": len(lines), "default_template": !custom}}
}

func handleModules(ctx context.Context, call provider.Call) contract.Outcome {
	names, exporters, err := newClient().Modules(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	found := make([]fields, 0, len(names))
	for _, name := range names {
		p := client.Lookup(name)
		found = append(found, fields{"name": name, "read": p.Read, "sample": p.Sample, "export_csv": p.CSV, "export_json": p.JSON})
		var uses []string
		for _, use := range []struct {
			name    string
			allowed bool
		}{{"read", p.Read}, {"sample", p.Sample}, {"export-csv", p.CSV}, {"export-json", p.JSON}} {
			if use.allowed {
				uses = append(uses, use.name)
			}
		}
		if len(uses) == 0 {
			uses = []string{"-"}
		}
		provider.PrintLine(call, name+"  "+strings.Join(uses, ", "))
	}
	note(call, "glances.text.exporters", exporters)
	return contract.Outcome{Data: fields{
		"plugins": found, "plugin_count": len(found), "exporters": exporters, "exporter_count": len(exporters),
	}}
}

func export(ctx context.Context, call provider.Call, format string) contract.Outcome {
	seconds, err := interval(call)
	cycles := 0
	if err == nil {
		cycles, err = number(call, "cycles", "cycles", client.DefaultCycles, client.MinCycles, client.MaxRepeats)
	}
	if err != nil {
		return mapError(call, err)
	}
	e := client.Export{
		Format: format, Path: call.Args[0], Replace: call.Flags["force"] == "true", Plugins: call.Lists["plugin"],
		Interval: seconds, Cycles: cycles, DryRun: call.Flags["dry-run"] == "true",
	}
	saved, err := newClient().Export(ctx, call, e)
	var typed *client.Error
	if errors.As(err, &typed) && typed.Code == contract.ConfirmationRequired && !e.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, e.Path)
		if !confirmed {
			return denied
		}
		e.Replace = true
		saved, err = newClient().Export(ctx, call, e)
	}
	if err != nil {
		return mapError(call, err)
	}
	data := fields{"output": e.Path, "plugins": saved.Plugins, "interval_seconds": seconds, "cycles": cycles}
	names := fields{"Output": provider.Display(e.Path), "Size": call.Printer.Size(saved.BytesWritten), "Names": strings.Join(saved.Plugins, ", ")}
	if e.DryRun {
		provider.PrintLine(call, call.Printer.T("glances.text.export_dry_run", names))
		data["dry_run"], data["overwrite"] = true, saved.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, saved.Overwrite)
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("glances.text.export_done", names))
	note(call, "glances.text.without_data", saved.Empty)
	data["bytes_written"], data["without_data"], data["without_data_count"] = saved.BytesWritten, saved.Empty, len(saved.Empty)
	if format == "csv" {
		provider.PrintLine(call, call.Printer.T("glances.text.rows", fields{"Rows": saved.Rows, "Columns": saved.Columns}))
		if saved.Uneven > 0 {
			provider.PrintLine(call, call.Printer.T("glances.text.uneven", fields{"Rows": saved.Uneven}))
		}
		if !saved.Complete {
			provider.PrintLine(call, call.Printer.T("glances.text.incomplete", nil))
		}
		data["row_count"], data["column_count"], data["uneven_rows"], data["complete"] = saved.Rows, saved.Columns, saved.Uneven, saved.Complete
	}
	return contract.Outcome{Data: data}
}
