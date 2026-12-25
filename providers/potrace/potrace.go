// Package potrace provides local bitmap tracing commands.
package potrace

import (
	"context"
	"embed"
	"errors"
	"math"
	"strings"

	"github.com/pascalandy/nicely/providers/potrace/client"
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

// Provider registers the potrace commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"potrace trace": write, "potrace pages": write, "potrace smooth": write,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bitmap *client.BitmapError
	var multiple *client.MultipleImagesError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "potrace.error.conflict", "potrace.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bitmap):
		return provider.Fail(call, client.CodeInputInvalid, "potrace.error.bitmap", "potrace.hint.bitmap."+bitmap.Cause, fields{"Path": provider.Display(bitmap.Path)})
	case errors.As(err, &multiple):
		return provider.Fail(call, client.CodeMultipleImages, "potrace.error.multiple", "potrace.hint.multiple",
			fields{"Path": provider.Display(multiple.Path), "Total": multiple.Count})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "potrace.error.invalid", "potrace.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "potrace.error.runtime", "potrace.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	f := call.Flags
	on := func(name string) bool { return f[name] == "true" }
	r := client.Request{Verb: strings.TrimPrefix(call.Path, "potrace "), DryRun: on("dry-run"), Force: on("force"), Options: client.Options{
		Format: f["format"], TurnPolicy: f["turn-policy"], Speckle: f["speckle"], Corner: f["corner"], Tolerance: f["curve-tolerance"],
		Threshold: f["threshold"], NoOptimize: on("no-curve-optimization"), Invert: on("invert"), Precision: f["precision"],
		Width: f["width"], Height: f["height"], Resolution: f["resolution"], Scale: f["scale"], Rotate: f["rotate"], Margin: f["margin"],
		Color: f["color"], Fill: f["fill-color"], Compression: f["compression"], PageSize: f["page-size"], Gamma: f["gamma"],
		Tight: on("tight"), Opaque: on("opaque"), Group: on("group"), Flat: on("flat"),
	}}
	if len(call.Args) > 1 {
		r.Inputs, r.Output = call.Args[:1], call.Args[1]
		if r.Verb == "pages" {
			r.Output, r.Inputs = call.Args[0], call.Args[1:]
		}
	}
	return r
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r, api := request(call), client.Client{Manifest: manifest}
	res, err := api.Write(ctx, call, r)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !r.DryRun {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, occupied.Path)
		if !confirmed {
			return denied
		}
		r.Force = true
		res, err = api.Write(ctx, call, r)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{
		"output": r.Output, "format": res.Format, "shapes": res.Shapes, "lines": res.Lines, "curves": res.Curves,
		"image_width": res.ImageWidth, "image_height": res.ImageHeight, "unit": res.Unit,
	}
	if res.Format != "geojson" {
		data["width"], data["height"] = round(res.Width), round(res.Height)
	}
	switch {
	case r.Verb == "pages":
		data["pages"], data["page_size"] = res.Pages, res.PageSize
	case r.Verb == "smooth":
		data["mean_gray"] = round(res.MeanGray)
	case res.Format == "svg":
		data["paths"], data["groups"] = res.Paths, res.Groups
	}
	text := "potrace.text.done"
	if r.DryRun {
		text = "potrace.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Output": provider.Display(r.Output), "Shapes": res.Shapes, "Images": res.Pages}))
	return contract.Outcome{Data: data}
}

// round keeps the two decimals that matter to a reader.
func round(n float64) float64 { return math.Round(n*100) / 100 }
