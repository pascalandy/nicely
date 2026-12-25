// Package img2pdf puts local images on the pages of a PDF, without a new compression.
package img2pdf

import (
	"context"
	"embed"
	"errors"
	"math"
	"strings"

	"github.com/pascalandy/nicely/providers/img2pdf/client"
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

// Provider registers the img2pdf commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"img2pdf convert": write, "img2pdf archive": write,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var image *client.ImageError
	var archive *client.ArchiveError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "img2pdf.error.conflict", "img2pdf.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &image):
		return provider.Fail(call, client.CodeImageInvalid, "img2pdf.error.image", "img2pdf.hint.image."+image.Cause, fields{"Path": provider.Display(image.Path)})
	case errors.As(err, &archive):
		return provider.Fail(call, client.CodeArchiveUnsuitable, "img2pdf.error.archive", "img2pdf.hint.archive."+archive.Cause, fields{"Page": archive.Page})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "img2pdf.error.invalid", "img2pdf.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "img2pdf.error.runtime", "img2pdf.hint.runtime", nil)
}

func write(ctx context.Context, call provider.Call) contract.Outcome {
	r := client.Request{
		Flags: call.Flags, Archive: call.Path == "img2pdf archive",
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	if len(call.Args) > 0 {
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
	}
	api := client.Client{Manifest: manifest}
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
	return answer(call, r, res)
}

func answer(call provider.Call, r client.Request, res client.Result) contract.Outcome {
	data := fields{
		"output": r.Output, "pages": res.Pages, "width": round(res.Width), "height": round(res.Height),
		"image_width": round(res.ImageWidth), "image_height": round(res.ImageHeight), "rotation": res.Rotation,
		"color_channels": res.Channels, "copied_images": res.Copied,
	}
	if !r.Archive {
		data["transparent_images"], data["dated"], data["inverted_colors"] = res.Masked, res.Dated, res.Inverted
		for _, name := range client.Settings {
			data[strings.ReplaceAll(name, "-", "_")+"_set"] = res.Applied[name]
		}
		for name, box := range res.Boxes {
			data[name+"_width"], data[name+"_height"] = round(box[0]), round(box[1])
		}
	}
	text := "img2pdf.text.done"
	if r.DryRun {
		text = "img2pdf.text.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, res.Replaces, provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Total": res.Pages, "Width": round(res.Width), "Height": round(res.Height),
	}))
	return contract.Outcome{Data: data}
}

// round keeps the two decimals that matter to a reader.
func round(n float64) float64 { return math.Round(n*100) / 100 }
