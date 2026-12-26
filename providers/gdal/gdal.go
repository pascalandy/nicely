// Package gdal provides local commands for maps, elevation models, and other geospatial data.
package gdal

import (
	"context"
	"embed"
	"errors"
	"maps"
	"strings"

	"github.com/pascalandy/nicely/providers/gdal/client"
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

// Provider registers the gdal commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: handlers()}

type fields = map[string]any

func handlers() map[string]provider.Handler {
	list := map[string]provider.Handler{}
	for _, verb := range client.Writers() {
		list["gdal "+verb] = write
	}
	for _, verb := range client.Readers() {
		list["gdal "+verb] = read
	}
	return list
}

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var exists *client.FolderExistsError
	var dataset *client.DatasetError
	var refused *client.RefusedError
	var invalid *client.InvalidError
	var lacking *client.PackageError
	fail := func(code contract.Code, id string, data fields) contract.Outcome {
		return provider.Fail(call, code, "gdal.error."+id, "gdal.hint."+id, data)
	}
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return fail(client.CodeOutputConflict, "conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &exists):
		return fail(client.CodeFolderExists, "folder", fields{"Path": provider.Display(exists.Path)})
	case errors.As(err, &dataset):
		return fail(client.CodeDatasetInvalid, "dataset", fields{"Detail": i18n.Clip(dataset.Detail)})
	case errors.As(err, &refused):
		return fail(client.CodeValueRefused, "refused", fields{"Detail": i18n.Clip(refused.Detail)})
	case errors.As(err, &lacking):
		return fail(contract.PrereqMissing, "package", fields{"Package": lacking.Package})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "gdal.error.invalid", "gdal.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "gdal.error.runtime", "gdal.hint.runtime", fields{"Detail": i18n.Clip(err.Error())})
}

func request(ctx context.Context, call provider.Call) client.Request {
	r := client.Request{
		Verb: strings.TrimPrefix(call.Path, "gdal "), Args: call.Args, Flags: call.Flags, Lists: call.Lists,
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	if call.Mode == contract.Interactive {
		r.Confirm = func(path string) error {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return &client.WrapError{Outcome: denied}
			}
			return nil
		}
	}
	return r
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r := request(ctx, call)
	res, err := client.Client{Manifest: manifest}.Write(ctx, call, r)
	if err != nil {
		out := failure(call, err)
		if res.Published > 0 {
			out.Data = fields{"files": res.Published, "outputs": outputs(res.Files[:res.Published])}
		}
		return out
	}
	data := fields{"output": res.Output, "files": len(res.Files), "outputs": outputs(res.Files), "messages": res.Messages}
	maps.Copy(data, res.Facts)
	state := "done"
	if r.DryRun {
		state = "plan"
	}
	provider.PrintLine(call, call.Printer.T("gdal.text.write."+state, fields{"Output": provider.Display(res.Output), "Files": len(res.Files), "Size": call.Printer.Size(res.Bytes())}))
	describe(call, res.Facts)
	warn(call, res.Messages)
	if !r.DryRun {
		data["bytes_written"] = res.Bytes()
		return contract.Outcome{Data: data}
	}
	replaced := res.Overwrites()
	pending := []provider.PendingCheck{}
	if replaced > 0 {
		pending = append(pending, provider.PendingWrite(call.Printer, true)...)
	}
	if replaced < len(res.Files) {
		pending = append(pending, provider.PendingWrite(call.Printer, false)...)
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, replaced > 0, pending
	return contract.Outcome{Data: data}
}

func outputs(files []client.File) []fields {
	list := make([]fields, len(files))
	for i, f := range files {
		list[i] = fields{"path": f.Path, "bytes": f.Bytes}
	}
	return list
}

func read(ctx context.Context, call provider.Call) contract.Outcome {
	facts, messages, err := client.Client{Manifest: manifest}.Read(ctx, call, request(ctx, call))
	if err != nil {
		return failure(call, err)
	}
	data := fields{"messages": messages}
	maps.Copy(data, facts)
	if len(call.Args) > 0 {
		data["input"] = call.Args[0]
		provider.PrintLine(call, call.Printer.T("gdal.text.read", fields{"Path": provider.Display(call.Args[0])}))
	}
	describe(call, facts)
	warn(call, messages)
	return contract.Outcome{Data: data}
}

// lines gives the text for people, by the key that only this kind of answer holds.
var lines = []struct{ key, id string }{
	{"checksum", "raster"},
	{"vertices", "vector"},
	{"arrays", "cube"},
	{"members", "zip"},
	{"problem_count", "verdict"},
	{"layer_count", "pdf"},
	{"indexed_files", "index"},
	{"tiles", "tiles"},
	{"parts", "parts"},
	{"identical", "compare"},
	{"identified", "identify"},
	{"column", "pixel"},
	{"schema", "schema"},
	{"folders", "list"},
	{"seek_optimized", "sozip"},
	{"readable", "readable"},
	{"frames", "frames"},
	{"writable", "drivers"},
}

func describe(call provider.Call, facts fields) {
	for _, l := range lines {
		if facts[l.key] == nil {
			continue
		}
		data := fields{}
		for name, v := range facts {
			if s, ok := v.(string); ok {
				v = i18n.Clip(s)
			}
			data[name] = v
		}
		if data["value"] == nil {
			data["value"] = "-"
		}
		provider.PrintLine(call, call.Printer.T("gdal.text."+l.id, data))
	}
	for _, key := range []string{"details", "problems", "notes"} {
		list, _ := facts[key].([]string)
		for _, text := range list {
			provider.PrintLine(call, i18n.Clip(text))
		}
	}
	if list, ok := facts["datasets"].([]client.Dataset); ok {
		for _, d := range list {
			provider.PrintLine(call, call.Printer.T("gdal.text.entry", fields{"Name": provider.Display(d.Name), "Detail": d.Driver}))
		}
	}
	if list, ok := facts["entries"].([]fields); ok {
		for _, e := range list {
			provider.PrintLine(call, call.Printer.T("gdal.text.entry", fields{"Name": provider.Display(e["name"].(string)), "Detail": e["bytes"]}))
		}
	}
	if list, ok := facts["drivers"].([]fields); ok {
		for _, e := range list {
			provider.PrintLine(call, call.Printer.T("gdal.text.entry", fields{"Name": e["name"], "Detail": e["title"]}))
		}
	}
	if list, ok := facts["entries"].([]client.Member); ok {
		for _, e := range list {
			provider.PrintLine(call, call.Printer.T("gdal.text.entry", fields{"Name": provider.Display(e.Name), "Detail": e.Bytes}))
		}
	}
}

func warn(call provider.Call, messages []string) {
	for _, text := range messages {
		provider.PrintLine(call, call.Printer.T("gdal.text.warning", fields{"Text": i18n.Clip(text)}))
	}
}
