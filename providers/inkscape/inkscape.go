// Package inkscape exposes local drawing conversions and geometry queries.
package inkscape

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/inkscape/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"inkscape render": run, "inkscape vector": run, "inkscape plain": run, "inkscape page": run,
	"inkscape clean": run, "inkscape outline": run, "inkscape bounds": run, "inkscape object": run,
}}

type fields = map[string]any

func run(ctx context.Context, call provider.Call) contract.Outcome {
	dry := call.Flags["dry-run"] == "true"
	r, err := client.Run(ctx, call, manifest, call.Flags["force"] == "true")
	if errors.Is(err, client.ErrOccupied) {
		if dry {
			return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(call.Args[1])})
		}
		ok, denied := provider.ConfirmOverwrite(ctx, call, call.Args[1])
		if !ok {
			return denied
		}
		r, err = client.Run(ctx, call, manifest, true)
	}
	if err != nil {
		return failure(call, err)
	}
	if r.Format == "" {
		for _, b := range r.Objects {
			provider.PrintLine(call, call.Printer.T("inkscape.row", fields{"ID": provider.Display(b.ID), "X": b.X, "Y": b.Y, "Width": b.Width, "Height": b.Height}))
		}
		return contract.Outcome{Data: fields{"count": len(r.Objects), "objects": r.Objects}}
	}
	data := fields{"output": call.Args[1], "format": r.Format}
	if r.Format == "png" {
		data["width"], data["height"] = r.Width, r.Height
	}
	text := "inkscape.done"
	if dry {
		text = "inkscape.plan"
		data["dry_run"], data["overwrite"], data["pending_checks"] = true, r.Overwrite, provider.PendingWrite(call.Printer, r.Overwrite)
	} else {
		data["bytes_written"] = r.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{"Path": provider.Display(call.Args[1])}))
	return contract.Outcome{Data: data}
}

func failure(call provider.Call, err error) contract.Outcome {
	var problem *client.Failure
	var drawing *client.Drawing
	switch {
	case errors.As(err, &problem):
		return problem.Outcome
	case errors.Is(err, client.ErrOptions):
		return provider.Fail(call, contract.UsageInvalid, "inkscape.usage", "inkscape.options", nil)
	case errors.As(err, &drawing):
		return provider.Fail(call, client.BadInput, "inkscape.invalid", "inkscape.fix."+drawing.Cause, nil)
	case errors.Is(err, platform.ErrOutputChanged):
		return provider.Fail(call, client.Conflict, "inkscape.conflict", "inkscape.retry", nil)
	}
	return provider.Fail(call, contract.Runtime, "inkscape.runtime", "inkscape.inspect", nil)
}
