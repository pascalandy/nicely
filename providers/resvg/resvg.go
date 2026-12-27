// Package resvg exposes SVG rasterization and inspection.
package resvg

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/resvg/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"resvg render": handle, "resvg drawing": handle, "resvg object": handle, "resvg page": handle, "resvg profile": handle,
	"resvg bounds": handle, "resvg objects": handle, "resvg fonts": handle,
}}

type fields = map[string]any

func handle(ctx context.Context, c provider.Call) contract.Outcome {
	dry := c.Flags["dry-run"] == "true"
	r, err := client.Run(ctx, c, manifest, c.Flags["force"] == "true")
	if errors.Is(err, client.ErrOccupied) {
		path := c.Args[len(c.Args)-1]
		if dry {
			return provider.Fail(c, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(path)})
		}
		yes, no := provider.ConfirmOverwrite(ctx, c, path)
		if !yes {
			return no
		}
		r, err = client.Run(ctx, c, manifest, true)
	}
	if err != nil {
		return failure(c, err)
	}
	print := func(key string, data fields) { provider.PrintLine(c, c.Printer.T("resvg."+key, data)) }
	var data fields
	switch c.Path {
	case "resvg fonts":
		data = fields{"families": 5, "faces": len(r.Fonts) - 5, "lines": r.Fonts}
		for _, line := range r.Fonts {
			print("font", fields{"Face": provider.Display(line)})
		}
	case "resvg bounds", "resvg objects":
		data = fields{"count": len(r.Boxes), "objects": r.Boxes}
		for _, b := range r.Boxes {
			if c.Path == "resvg bounds" {
				data = fields{"x": b.X, "y": b.Y, "width": b.Width, "height": b.Height}
			}
			print("box", fields{"ID": provider.Display(b.ID), "X": b.X, "Y": b.Y, "Width": b.Width, "Height": b.Height})
		}
	default:
		path := c.Args[len(c.Args)-1]
		data = fields{"output": path, "width": r.Width, "height": r.Height, "visible_pixels": r.Visible}
		key := "saved"
		if dry {
			key = "plan"
			data["dry_run"], data["overwrite"], data["pending_checks"] = true, r.Overwrite, provider.PendingWrite(c.Printer, r.Overwrite)
		} else {
			data["bytes_written"] = r.Bytes
		}
		print(key, fields{"Output": provider.Display(path), "Width": r.Width, "Height": r.Height})
		if len(r.Times) > 0 {
			data["stages"], data["milliseconds"] = len(r.Times), r.Times
			for i, n := range r.Times {
				print("time", fields{"Stage": n, "Name": client.Stages[i]})
			}
		}
	}
	return contract.Outcome{Data: data}
}

func failure(c provider.Call, err error) contract.Outcome {
	var f *client.Failure
	switch {
	case errors.As(err, &f):
		return f.Outcome
	case errors.Is(err, client.ErrInput):
		return provider.Fail(c, "RESVG_INPUT_INVALID", "resvg.bad", "resvg.repair", nil)
	case errors.Is(err, client.ErrUsage):
		return provider.Fail(c, contract.UsageInvalid, "resvg.invalid", "resvg.fix", nil)
	case errors.Is(err, client.ErrConflict):
		return provider.Fail(c, "RESVG_OUTPUT_CONFLICT", "resvg.conflict", "resvg.retry", nil)
	}
	return provider.Fail(c, contract.Runtime, "resvg.runtime", "resvg.inspect", nil)
}
