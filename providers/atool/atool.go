// Package atool makes, unpacks, reads, compares, and converts local archives through Nicely.
package atool

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/atool/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the atool commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"atool list":        handleList,
		"atool cat":         handleCat,
		"atool diff":        handleDiff,
		"atool extract":     handleExtract,
		"atool extract-to":  handleExtractTo,
		"atool create":      handleCreate,
		"atool create-each": handleCreateEach,
		"atool repack":      handleRepack,
		"atool repack-each": handleRepackEach,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func mapError(call provider.Call, err error) contract.Outcome {
	if wrapped, ok := errors.AsType[*client.WrapError](err); ok {
		return wrapped.Outcome
	}
	if e, ok := errors.AsType[*client.CodeError](err); ok {
		return provider.Fail(call, e.Code, "atool.error."+e.Text, "atool.hint."+e.Text, fields{
			"Path": provider.Display(e.Path), "Detail": provider.Display(e.Detail),
		})
	}
	if e, ok := errors.AsType[*client.OverwriteError](err); ok {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(e.Path)})
	}
	if e, ok := errors.AsType[*client.UsageError](err); ok {
		return provider.Fail(call, contract.UsageInvalid, "atool.error.usage", "atool.hint."+e.Hint, fields{"Detail": i18n.Clip(e.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "atool.error.system", "atool.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func on(call provider.Call, flag string) bool { return call.Flags[flag] == "true" }

func usage(hint, detail string) error { return &client.UsageError{Hint: hint, Detail: detail} }

func totals(data fields, t client.Totals) fields {
	data["files"], data["folders"], data["links"], data["bytes"] = t.Files, t.Folders, t.Links, t.Bytes
	return data
}

// say prints the text whose plural form follows the count, and gives the data of the same result.
func say(call provider.Call, data fields, id string, count int, more fields) contract.Outcome {
	provider.PrintLine(call, call.Printer.N(id, count, more))
	return contract.Outcome{Data: data}
}

func handleList(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().List(ctx, call, call.Args, call.Flags["format"])
	if err != nil {
		return mapError(call, err)
	}
	for _, e := range res.Entries {
		id := "atool.text.entry"
		if e.Target != "" {
			id = "atool.text.entry_link"
		}
		provider.PrintLine(call, call.Printer.T(id, fields{"Name": provider.Display(e.Name), "Target": provider.Display(e.Target)}))
	}
	data := totals(fields{"entries": res.Entries, "formats": res.Formats, "count": len(res.Entries)}, res.Totals)
	return say(call, data, "atool.text.list_done", len(res.Entries), fields{"Size": call.Printer.Size(res.Bytes)})
}

func handleCat(ctx context.Context, call provider.Call) contract.Outcome {
	if len(call.Args) == 0 {
		return mapError(call, usage("input", "give one archive"))
	}
	text, format, err := newClient().Cat(ctx, call, call.Args[0], call.Flags["format"], call.Args[1:])
	if err != nil {
		return mapError(call, err)
	}
	lines := 0
	for _, r := range text {
		if r == '\n' {
			lines++
		}
	}
	data := fields{"archive": call.Args[0], "format": format, "text": text, "bytes": len(text), "lines": lines}
	return say(call, data, "atool.text.cat", lines, fields{"Text": text})
}

func handleDiff(ctx context.Context, call provider.Call) contract.Outcome {
	if len(call.Args) != 2 {
		return mapError(call, usage("input", "give two archives"))
	}
	res, err := newClient().Diff(ctx, call, call.Args[0], call.Args[1])
	if err != nil {
		return mapError(call, err)
	}
	same := res.Text == ""
	data := fields{
		"first": call.Args[0], "second": call.Args[1], "identical": same, "diff": res.Text, "changed": res.Changed,
		"only_first": res.OnlyFirst, "only_second": res.OnlyLast, "lines_added": res.Added, "lines_removed": res.Removed,
	}
	if same {
		return say(call, data, "atool.text.diff_same", 0, nil)
	}
	return say(call, data, "atool.text.diff", res.Changed+res.OnlyFirst+res.OnlyLast, fields{"Diff": res.Text})
}

func handleExtract(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.ExtractRequest{Folder: into(call), Archives: call.Args, Subdir: on(call, "subdir")}
	if len(r.Archives) == 0 || (len(r.Archives) > 1 && len(call.Lists["member"]) > 0) {
		return mapError(call, usage("one_archive", "give one archive or more, and only one with --member"))
	}
	return extract(ctx, call, r)
}

func handleExtractTo(ctx context.Context, call provider.Call) contract.Outcome {
	if len(call.Args) != 2 {
		return mapError(call, usage("input", "give the folder and one archive"))
	}
	return extract(ctx, call, client.ExtractRequest{Folder: call.Args[0], Archives: call.Args[1:], Direct: true})
}

func into(call provider.Call) string {
	if folder := call.Flags["into"]; folder != "" {
		return folder
	}
	return "."
}

func extract(ctx context.Context, call provider.Call, r client.ExtractRequest) contract.Outcome {
	r.Format, r.Members, r.DryRun = call.Flags["format"], call.Lists["member"], on(call, "dry-run")
	res, err := newClient().Extract(ctx, call, r)
	if err != nil {
		return mapError(call, err)
	}
	data := totals(fields{"folder": r.Folder, "items": res.Items, "folders_made": res.Wrapped, "creates_folder": res.Creates}, res.Totals)
	text := fields{"Folder": provider.Display(r.Folder), "Size": call.Printer.Size(res.Bytes)}
	for _, item := range res.Items {
		provider.PrintLine(call, call.Printer.T("atool.text.entry", fields{"Name": provider.Display(item)}))
	}
	if r.DryRun {
		data["dry_run"], data["pending_checks"] = true, provider.PendingWrite(call.Printer, false)
		return say(call, data, "atool.text.extract_plan", res.Files, text)
	}
	return say(call, data, "atool.text.extract_done", res.Files, text)
}
