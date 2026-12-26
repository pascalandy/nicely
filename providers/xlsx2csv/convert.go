// Package xlsx2csv provides the command that converts Excel sheets to CSV.
package xlsx2csv

import (
	"context"
	"embed"

	"github.com/pascalandy/nicely/providers/xlsx2csv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the xlsx2csv commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"xlsx2csv convert": convert,
}}

type fields = map[string]any

func convert(ctx context.Context, c provider.Call) contract.Outcome {
	confirm := func() *contract.Outcome {
		ok, denied := provider.ConfirmOverwrite(ctx, c, c.Args[1])
		if !ok {
			return &denied
		}
		return nil
	}
	res, bad, fail := client.Convert(ctx, c, manifest, confirm)
	if bad != nil {
		return *bad
	}
	if fail != nil {
		if fail.Code == contract.ConfirmationRequired {
			return provider.Fail(c, fail.Code, "confirm.required", "confirm.hint", fields{"Path": provider.Display(c.Args[1])})
		}
		return provider.Fail(c, fail.Code, "xlsx2csv.error."+fail.Key, "xlsx2csv.hint."+fail.Key, nil)
	}
	output := c.Args[1]
	data := fields{"output": output, "sheets": res.Sheets, "bytes": res.Bytes, "review_cells": res.Review}
	key := "xlsx2csv.done"
	if c.Flags["dry-run"] == "true" {
		key = "xlsx2csv.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Overwrite, provider.PendingWrite(c.Printer, res.Overwrite)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(c, c.Printer.T(key, fields{"Output": provider.Display(output), "Sheets": res.Sheets, "Bytes": res.Bytes}))
	if res.Review > 0 {
		provider.PrintLine(c, c.Printer.T("xlsx2csv.warn", fields{"Total": res.Review}))
	}
	return contract.Outcome{Data: data}
}
