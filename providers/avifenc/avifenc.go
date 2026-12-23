// Package avifenc provides bounded local AVIF encoding commands.
package avifenc

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/avifenc/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the avifenc commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"avifenc encode": encode, "avifenc grid": grid, "avifenc progressive": progressive, "avifenc layered": layered,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.ConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, "AVIFENC_OUTPUT_CONFLICT", "avifenc.error.conflict", "avifenc.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var media *client.InvalidMediaError
	if errors.As(err, &media) {
		return provider.Fail(call, "AVIFENC_INVALID_MEDIA", "avifenc.error.media", "avifenc.hint.media", nil)
	}
	var grid *client.InvalidGridError
	if errors.As(err, &grid) {
		return provider.Fail(call, "AVIFENC_INVALID_GRID", "avifenc.error.grid", "avifenc.hint.grid", nil)
	}
	var invalid *client.InvalidError
	if errors.As(err, &invalid) {
		return provider.Fail(call, contract.UsageInvalid, "avifenc.error.invalid", "avifenc.hint.invalid", nil)
	}
	return provider.Fail(call, contract.Runtime, "avifenc.error.runtime", "avifenc.hint.runtime", nil)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

// base reads the input, the output, and the switches that every command shares.
func base(call provider.Call) client.Request {
	return client.Request{
		Inputs: []string{at(call.Args, 0)},
		Output: at(call.Args, 1),
		DryRun: call.Flags["dry-run"] == "true",
		Force:  call.Flags["force"] == "true",
	}
}

func encode(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call)
	req.Mode = client.Still
	req.Quality = call.Flags["quality"]
	req.AlphaQuality = call.Flags["alpha-quality"]
	req.Speed = call.Flags["speed"]
	req.Lossless = call.Flags["lossless"] == "true"
	req.Depth = call.Flags["depth"]
	req.YUV = call.Flags["yuv"]
	req.Target = call.Flags["target-size"]
	return convert(ctx, call, req)
}

func grid(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call)
	req.Mode = client.Grid
	req.Grid = call.Flags["grid"]
	return convert(ctx, call, req)
}

func progressive(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call)
	req.Mode = client.Progressive
	return convert(ctx, call, req)
}

func layered(ctx context.Context, call provider.Call) contract.Outcome {
	req := client.Request{
		Mode:   client.Layered,
		Inputs: call.Lists["layer"],
		Output: at(call.Args, 0),
		DryRun: call.Flags["dry-run"] == "true",
		Force:  call.Flags["force"] == "true",
	}
	return convert(ctx, call, req)
}

func convert(ctx context.Context, call provider.Call, req client.Request) contract.Outcome {
	res, err := (client.Client{Manifest: manifest}).Convert(ctx, call, req)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = (client.Client{Manifest: manifest}).Convert(ctx, call, req)
	}
	if err != nil {
		return failure(call, err)
	}
	data := answer(req, res)
	if req.DryRun {
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("avifenc.text.done", fields{"Output": provider.Display(res.Output), "Size": call.Printer.Size(res.Bytes)}))
	data["bytes_written"] = res.Bytes
	data["width"] = res.Width
	data["height"] = res.Height
	data["bit_depth"] = res.BitDepth
	data["frames"] = res.Frames
	if res.LosslessVerified {
		data["lossless_verified"] = true
	}
	return contract.Outcome{Data: data}
}

// answer holds the keys that every command of this provider shares, by mode.
func answer(req client.Request, res client.Result) fields {
	if req.Mode == client.Layered {
		return fields{"output": res.Output, "layers": len(res.Inputs)}
	}
	data := fields{"input": res.Inputs[0], "output": res.Output}
	if req.Mode == client.Grid {
		data["grid"] = req.Grid
	}
	return data
}
