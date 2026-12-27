// Package visidata exposes local batch operations on CSV sheets.
package visidata

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/pascalandy/nicely/providers/visidata/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{
	Manifest: manifest, Locales: locales, Skill: skill,
	Handlers: map[string]provider.Handler{
		"visidata sheet": handle, "visidata cell": handle, "visidata replay": handle,
		"visidata export": handle, "visidata profile": handle, "visidata options": handle,
	},
}

type fields = map[string]any

func handle(ctx context.Context, call provider.Call) contract.Outcome {
	if problem := client.Check(ctx, call, manifest); problem != nil {
		return *problem
	}
	r, err := client.Prepare(ctx, call, manifest)
	dry := call.Flags["dry-run"] == "true"
	if errors.Is(err, fs.ErrExist) && !dry {
		if ok, denied := provider.ConfirmOverwrite(ctx, call, r.Output.Path); !ok {
			return denied
		}
		r.Output.Replace = true
		err = r.Output.Check()
	}
	if err != nil {
		return failure(call, r, err, true)
	}
	path := provider.Display(r.Output.Path)
	if dry {
		provider.PrintLine(call, call.Printer.T("visidata.plan", fields{"Path": path}))
		return contract.Outcome{Data: fields{"dry_run": true, "output": r.Output.Path, "overwrite": r.Output.Replace, "pending_checks": provider.PendingWrite(call.Printer, r.Output.Replace)}}
	}
	result, problem, err := client.Run(ctx, call, manifest, r)
	if problem != nil {
		return *problem
	}
	if err != nil {
		return failure(call, r, err, false)
	}
	if r.Output.Path != "" {
		provider.PrintLine(call, call.Printer.T("visidata.saved", fields{"Bytes": result.Bytes, "Path": path}))
		return contract.Outcome{Data: fields{"output": r.Output.Path, "bytes_written": result.Bytes}}
	}
	data := fields{"rows": result.Rows, "value": result.Value}
	if r.Job == "options" {
		data["options"] = result.Options
	}
	if r.Job == "cell" {
		data["column"] = r.Column
		data["row"] = r.Row
	}
	if r.Job == "replay" {
		data["ascending"] = r.Ascending
		data["first_source_row"] = r.First
	}
	provider.PrintLine(call, call.Printer.T("visidata.value", fields{"Value": result.Value}))
	return contract.Outcome{Data: data}
}

func failure(call provider.Call, r client.Request, err error, preparing bool) contract.Outcome {
	if errors.Is(err, fs.ErrExist) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(r.Output.Path)})
	}
	if preparing || errors.Is(err, client.ErrFormat) {
		var upstream *client.Failure
		if errors.As(err, &upstream) {
			return upstream.Outcome
		}
		key := "destination"
		switch {
		case errors.Is(err, client.ErrInvalid):
			key = "input"
		case errors.Is(err, client.ErrCoordinates):
			key = "coordinates"
		case errors.Is(err, client.ErrLog):
			key = "log"
		case errors.Is(err, client.ErrFormat):
			key = "format"
		}
		return provider.Fail(call, contract.UsageInvalid, "visidata.error."+key, "visidata.hint."+key, nil)
	}
	return provider.Fail(call, contract.Runtime, "visidata.failed", "visidata.retry", nil)
}
