// Package librsvg provides local SVG conversion commands.
package librsvg

import (
	"context"
	"embed"
	"errors"
	"math"
	"strings"

	"github.com/pascalandy/nicely/providers/librsvg/client"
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

// Provider registers the librsvg commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"librsvg render": write, "librsvg pages": write, "librsvg flatten": write,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var bad *client.DrawingError
	var object *client.ObjectError
	var missing *client.MissingError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "librsvg.error.conflict", "librsvg.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &bad):
		return provider.Fail(call, client.CodeInputInvalid, "librsvg.error.drawing", "librsvg.hint.drawing."+bad.Cause, fields{"Path": provider.Display(bad.Path)})
	case errors.As(err, &object):
		return provider.Fail(call, client.CodeObjectMissing, "librsvg.error.object", "librsvg.hint.object", fields{"Path": provider.Display(object.Path)})
	case errors.As(err, &missing):
		return provider.Fail(call, client.CodeResourceMissing, "librsvg.error.missing", "librsvg.hint.missing", fields{"Total": missing.Count})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "librsvg.error.invalid", "librsvg.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "librsvg.error.runtime", "librsvg.hint.runtime", nil)
}

func request(call provider.Call) client.Request {
	f := call.Flags
	on := func(name string) bool { return f[name] == "true" }
	r := client.Request{Verb: strings.TrimPrefix(call.Path, "librsvg "), DryRun: on("dry-run"), Force: on("force"), Options: client.Options{
		Format: f["format"], DPI: f["dpi"], Zoom: f["zoom"], XZoom: f["x-zoom"], YZoom: f["y-zoom"], Width: f["width"], Height: f["height"],
		PageWidth: f["page-width"], PageHeight: f["page-height"], Top: f["top"], Left: f["left"], Background: f["background-color"],
		Stylesheet: f["stylesheet"], Language: f["accept-language"], Object: f["export-id"],
		KeepAspect: on("keep-aspect-ratio"), Unlimited: on("unlimited"), AllowMissing: on("allow-missing"),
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
		"output": r.Output, "format": res.Format, "width": round(res.Width), "height": round(res.Height), "unit": res.Unit,
		"missing_resources": res.Missing, "broken_references": res.Broken, "ignored_rules": res.Ignored,
	}
	switch r.Verb {
	case "render":
		data["transparent"], data["visible_pixels"] = res.Transparent, res.Visible
	case "pages":
		data["pages"] = res.Pages
	case "flatten":
		data["elements"] = res.Elements
	}
	text := "librsvg.text.done"
	if r.DryRun {
		text = "librsvg.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Width": round(res.Width), "Height": round(res.Height), "Unit": res.Unit,
	}))
	if lost := res.Missing + res.Broken + res.Ignored; lost > 0 {
		provider.PrintLine(call, call.Printer.T("librsvg.text.losses", fields{"Missing": res.Missing, "Broken": res.Broken, "Ignored": res.Ignored}))
	}
	return contract.Outcome{Data: data}
}

// round keeps the two decimals that matter to a reader.
func round(n float64) float64 { return math.Round(n*100) / 100 }
