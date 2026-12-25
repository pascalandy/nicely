// Package qrencode provides local QR Code commands.
package qrencode

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/qrencode/client"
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

// Provider registers the qrencode commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"qrencode encode": encode, "qrencode micro": encode, "qrencode split": split, "qrencode show": show,
}}

type fields = map[string]any

func api() client.Client { return client.Client{Manifest: manifest} }

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var partial *client.PartialError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var large *client.TooLargeError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &partial):
		return provider.Fail(call, client.CodePartialOutput, "qrencode.error.partial", "qrencode.hint.partial",
			fields{"Path": provider.Display(partial.Path), "Done": partial.Done, "Total": partial.Total})
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Paths[0])})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "qrencode.error.conflict", "qrencode.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &large):
		return provider.Fail(call, client.CodeDataTooLarge, "qrencode.error.large", "qrencode.hint.large."+strings.TrimPrefix(call.Path, "qrencode "), nil)
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "qrencode.error.invalid", "qrencode.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "qrencode.error.runtime", "qrencode.hint.runtime", nil)
}

func options(call provider.Call) client.Options {
	f := call.Flags
	return client.Options{
		Text: f["text"], Input: f["input"], Level: f["level"], Version: f["symbol-version"], Margin: f["margin"],
		Format: f["format"], Size: f["size"], DPI: f["dpi"], Foreground: f["foreground"], Background: f["background"],
		Micro: call.Path == "qrencode micro", StrictVersion: f["strict-version"] == "true",
		IgnoreCase: f["ignore-case"] == "true", EightBits: f["eight-bit"] == "true",
	}
}

// write runs an image command, and asks for each occupied output in a terminal.
func write(ctx context.Context, call provider.Call, run func(context.Context, provider.Call, client.Request) (client.Result, error)) (client.Result, *contract.Outcome) {
	r := client.Request{Options: options(call), DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true"}
	if len(call.Args) > 0 {
		r.Output = call.Args[0]
	}
	res, err := run(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	var partial *client.PartialError
	if errors.As(err, &occupied) && !errors.As(err, &partial) && !r.DryRun {
		for _, path := range occupied.Paths {
			if confirmed, denied := provider.ConfirmOverwrite(ctx, call, path); !confirmed {
				return res, &denied
			}
		}
		r.Confirmed = occupied.Paths
		res, err = run(ctx, call, r)
	}
	if err != nil {
		out := failure(call, err)
		return res, &out
	}
	return res, nil
}

func common(res client.Result) fields {
	data := fields{
		"format": res.Format, "level": res.Level, "symbol_version": res.Version, "modules": res.Modules,
		"width": res.Pixels, "margin": res.Margin, "data_bytes": res.DataBytes, "contrast_ratio": res.Contrast,
	}
	if res.DPI != 0 {
		data["dpi"] = res.DPI
	}
	return data
}

func plan(call provider.Call, res client.Result, data fields) {
	data["dry_run"], data["overwrite"] = true, res.Replaces
	checks := []provider.PendingCheck{}
	if res.Creates {
		checks = append(checks, provider.PendingWrite(call.Printer, false)...)
	}
	if res.Replaces {
		checks = append(checks, provider.PendingWrite(call.Printer, true)...)
	}
	data["pending_checks"] = checks
}

func encode(ctx context.Context, call provider.Call) contract.Outcome {
	res, problem := write(ctx, call, api().Encode)
	if problem != nil {
		return *problem
	}
	data, file, text := common(res), res.Files[0], "qrencode.text.done"
	data["output"] = file.Path
	if call.Flags["dry-run"] == "true" {
		plan(call, res, data)
		text = "qrencode.text.plan"
	} else {
		data["bytes_written"] = file.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(file.Path), "Version": res.Version, "Width": res.Pixels}))
	return contract.Outcome{Data: data}
}

func split(ctx context.Context, call provider.Call) contract.Outcome {
	res, problem := write(ctx, call, api().Split)
	if problem != nil {
		return *problem
	}
	data, text, files := common(res), "qrencode.text.done", []fields{}
	data["symbols"] = len(res.Files)
	dry := call.Flags["dry-run"] == "true"
	if dry {
		plan(call, res, data)
		text = "qrencode.text.plan"
	}
	for _, f := range res.Files {
		file := fields{"path": f.Path}
		if !dry {
			file["bytes_written"] = f.Bytes
		}
		files = append(files, file)
		provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(f.Path), "Version": res.Version, "Width": res.Pixels}))
	}
	data["outputs"] = files
	return contract.Outcome{Data: data}
}

func show(ctx context.Context, call provider.Call) contract.Outcome {
	d, err := api().Show(ctx, call, options(call), call.Flags["style"])
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, strings.TrimSuffix(d.Text, "\n"))
	return contract.Outcome{Data: fields{
		"drawing": d.Text, "style": d.Style, "level": d.Level, "symbol_version": d.Version, "modules": d.Modules, "lines": d.Lines,
		"columns": d.Columns, "drawing_bytes": d.Bytes, "data_bytes": d.DataBytes, "ink_marks_dark": d.InkMarksDark, "color": d.Color,
	}}
}
