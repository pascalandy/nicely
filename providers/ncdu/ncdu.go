// Package ncdu saves the disk usage of local folders as JSON exports with ncdu through Nicely.
package ncdu

import (
	"context"
	"embed"
	"errors"
	"maps"
	"strconv"

	"github.com/pascalandy/nicely/providers/ncdu/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the ncdu commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"ncdu export":  handleExport,
		"ncdu convert": handleConvert,
	},
}

type fields = map[string]any

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var typed *client.Error
	if !errors.As(err, &typed) {
		return provider.Fail(call, contract.Runtime, "ncdu.error.runtime", "ncdu.hint.runtime", nil)
	}
	value := provider.Display(typed.Value)
	if typed.Code == contract.ConfirmationRequired {
		return provider.Fail(call, typed.Code, "confirm.required", "confirm.hint", fields{"Path": value})
	}
	return provider.Fail(call, typed.Code, "ncdu.error."+typed.Reason, "ncdu.hint."+typed.Reason, fields{"Value": value})
}

// output reads the flags that the commands share.
func output(call provider.Call) (client.Output, error) {
	to := client.Output{
		Path: call.Args[1], Replace: call.Flags["force"] == "true",
		Extended: call.Flags["extended"] == "true", DryRun: call.Flags["dry-run"] == "true",
	}
	compress := call.Flags["compress"] == "true"
	if compress {
		to.Level = client.DefaultLevel
	}
	if value, given := call.Flags["compress-level"]; given {
		if !compress {
			return to, client.Usage("level_alone", value)
		}
		level, err := strconv.Atoi(value)
		if err != nil || level < client.MinLevel || level > client.MaxLevel {
			return to, client.Usage("level", value)
		}
		to.Level = level
	}
	return to, nil
}

// save runs one command, and asks a human before it replaces a file.
func save(ctx context.Context, call provider.Call, run func(client.Output) (client.Result, error)) (client.Output, client.Result, *contract.Outcome) {
	to, err := output(call)
	var result client.Result
	if err == nil {
		result, err = run(to)
	}
	var typed *client.Error
	if errors.As(err, &typed) && typed.Code == contract.ConfirmationRequired && !to.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, to.Path)
		if !confirmed {
			return to, result, &denied
		}
		to.Replace = true
		result, err = run(to)
	}
	if err != nil {
		failed := mapError(call, err)
		return to, result, &failed
	}
	return to, result, nil
}

func handleExport(ctx context.Context, call provider.Call) contract.Outcome {
	scan := client.Scan{Folder: call.Args[0], Patterns: call.Lists["exclude"], PatternFile: call.Flags["exclude-from"]}
	if value, given := call.Flags["exclude-from"]; given && value == "" {
		return mapError(call, client.Usage("not_a_file", value))
	}
	to, result, failed := save(ctx, call, func(to client.Output) (client.Result, error) {
		return client.Client{Manifest: manifest}.Export(ctx, call, scan, to)
	})
	if failed != nil {
		return *failed
	}
	data := fields{"folder": scan.Folder, "output": to.Path, "compressed": to.Level > 0}
	names := fields{"Input": provider.Display(scan.Folder), "Output": provider.Display(to.Path), "Size": call.Printer.Size(result.BytesWritten)}
	if to.DryRun {
		provider.PrintLine(call, call.Printer.T("ncdu.text.export_dry_run", names))
		data["extended"] = to.Extended
		return contract.Outcome{Data: planned(call, data, result)}
	}
	provider.PrintLine(call, call.Printer.T("ncdu.text.export_done", names))
	maps.Copy(data, totals(call, result))
	data["bytes_written"] = result.BytesWritten
	return contract.Outcome{Data: data}
}

func handleConvert(ctx context.Context, call provider.Call) contract.Outcome {
	source := call.Args[0]
	to, result, failed := save(ctx, call, func(to client.Output) (client.Result, error) {
		return client.Client{Manifest: manifest}.Convert(ctx, call, source, to)
	})
	if failed != nil {
		return *failed
	}
	data := fields{"input": source, "output": to.Path, "compressed": to.Level > 0, "details_dropped": result.DetailsDropped}
	names := fields{"Input": provider.Display(source), "Output": provider.Display(to.Path), "Size": call.Printer.Size(result.BytesWritten)}
	text := "ncdu.text.convert_done"
	if to.DryRun {
		text = "ncdu.text.convert_dry_run"
	}
	provider.PrintLine(call, call.Printer.T(text, names))
	if result.DetailsDropped {
		provider.PrintLine(call, call.Printer.T("ncdu.text.details_dropped"))
	}
	maps.Copy(data, totals(call, result))
	if to.DryRun {
		return contract.Outcome{Data: planned(call, data, result)}
	}
	data["bytes_written"] = result.BytesWritten
	return contract.Outcome{Data: data}
}

func planned(call provider.Call, data fields, result client.Result) fields {
	data["dry_run"], data["overwrite"] = true, result.Overwrite
	data["pending_checks"] = provider.PendingWrite(call.Printer, result.Overwrite)
	return data
}

// totals prints what an export holds and what it misses, and returns it as data.
func totals(call provider.Call, r client.Result) fields {
	provider.PrintLine(call, call.Printer.T("ncdu.text.totals", fields{
		"Root": provider.Display(r.Root), "Disk": call.Printer.Size(r.DiskBytes), "Files": r.Files, "Folders": r.Folders,
	}))
	for _, note := range []struct {
		id    string
		count int64
	}{{"excluded", r.Excluded}, {"other_filesystems", r.OtherFilesystems}, {"read_errors", r.ReadErrors}, {"non_utf8", r.NonUTF8}} {
		if note.count > 0 {
			provider.PrintLine(call, call.Printer.T("ncdu.text."+note.id, fields{"Entries": note.count}))
		}
	}
	return fields{
		"root": r.Root, "files": r.Files, "folders": r.Folders, "disk_bytes": r.DiskBytes, "file_bytes": r.FileBytes,
		"excluded": r.Excluded, "other_filesystems": r.OtherFilesystems, "read_errors": r.ReadErrors,
		"non_utf8": r.NonUTF8, "complete": r.ReadErrors == 0, "extended": r.Extended,
	}
}
