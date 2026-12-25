// Package graphicsmagick provides local image commands.
package graphicsmagick

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/graphicsmagick/client"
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

// Provider registers the graphicsmagick commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"graphicsmagick convert": write, "graphicsmagick combine": write, "graphicsmagick difference": write, "graphicsmagick composite": write,
	"graphicsmagick montage": write, "graphicsmagick mogrify": write, "graphicsmagick batch": write, "graphicsmagick conjure": write,
	"graphicsmagick identify": identify, "graphicsmagick compare": compare, "graphicsmagick benchmark": benchmark, "graphicsmagick time": timing,
	"graphicsmagick list": list,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bad *client.ImageError
	var size *client.SizeError
	var script *client.ScriptError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "graphicsmagick.error.conflict", "graphicsmagick.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bad):
		return provider.Fail(call, client.CodeImageInvalid, "graphicsmagick.error.image", "graphicsmagick.hint.image", fields{"Path": provider.Display(bad.Path)})
	case errors.As(err, &size):
		return provider.Fail(call, client.CodeSizeMismatch, "graphicsmagick.error.size", "graphicsmagick.hint.size", nil)
	case errors.As(err, &script):
		return provider.Fail(call, client.CodeScriptInvalid, "graphicsmagick.error.script", "graphicsmagick.hint.script", fields{"Line": script.Line, "Detail": i18n.Clip(script.Detail)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "graphicsmagick.error.invalid", "graphicsmagick.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "graphicsmagick.error.runtime", "graphicsmagick.hint.runtime", nil)
}

func verb(call provider.Call) string { return strings.TrimPrefix(call.Path, "graphicsmagick ") }

func request(ctx context.Context, call provider.Call) client.Request {
	r := client.Request{
		Verb: verb(call), Inputs: call.Args, Flags: call.Flags,
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	switch r.Verb {
	case "convert", "difference", "composite":
		last := len(call.Args) - 1
		r.Inputs, r.Output = call.Args[:last], call.Args[last]
	case "combine", "montage":
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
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

func describe(img client.Image, frames int) fields {
	return fields{
		"format": img.Format, "width": img.Width, "height": img.Height, "depth": img.Depth, "frames": frames,
		"colors": img.Colors, "alpha": img.Alpha, "quality": img.Quality, "signature": img.Signature,
	}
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
	first := res.Files[0]
	data := describe(first.Image, first.Frames)
	data["files"], data["outputs"], data["lossless"], data["delay"], data["loop"] = len(res.Files), outputs(res.Files), first.Lossless, first.Delay, first.Loop
	text, total, replaced := "graphicsmagick.text.done", int64(0), 0
	if r.DryRun {
		text = "graphicsmagick.text.plan"
	}
	for _, f := range res.Files {
		total += f.Bytes
		if f.Replaces {
			replaced++
		}
		provider.PrintLine(call, call.Printer.T(text, fields{
			"Output": provider.Display(f.Path), "Width": f.Width, "Height": f.Height, "Frames": f.Frames, "Size": call.Printer.Size(f.Bytes),
		}))
	}
	if !r.DryRun {
		data["bytes_written"] = total
		return contract.Outcome{Data: data}
	}
	pending := provider.PendingWrite(call.Printer, replaced > 0)
	if replaced > 0 && replaced < len(res.Files) {
		pending = append(pending, provider.PendingWrite(call.Printer, false)...)
	}
	data["dry_run"], data["overwrite"], data["pending_checks"] = true, replaced > 0, pending
	return contract.Outcome{Data: data}
}

func outputs(files []client.File) []fields {
	list := make([]fields, len(files))
	for i, f := range files {
		list[i] = describe(f.Image, f.Frames)
		list[i]["path"], list[i]["bytes"], list[i]["lossless"] = f.Path, f.Bytes, f.Lossless
	}
	return list
}
