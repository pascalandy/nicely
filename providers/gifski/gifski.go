// Package gifski makes animated GIF files from local PNG images or from one local video.
package gifski

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/gifski/client"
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

// Provider registers the gifski commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"gifski animate": write, "gifski convert": write,
}}

type fields = map[string]any

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var input *client.InputError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "gifski.error.conflict", "gifski.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &input):
		return provider.Fail(call, input.Code, "gifski.error."+input.Part(), "gifski.hint."+input.Part(), fields{"Path": provider.Display(input.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "gifski.error.invalid", "gifski.hint."+invalid.Hint, fields{"Detail": i18n.Clip(invalid.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "gifski.error.runtime", "gifski.hint.runtime", nil)
}

// request reads the arguments. The output comes first for animate, because its images have no fixed count.
func request(call provider.Call) client.Request {
	r := client.Request{
		Flags: call.Flags, Video: call.Path == "gifski convert",
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	switch {
	case r.Video && len(call.Args) == 2:
		r.Inputs, r.Output = call.Args[:1], call.Args[1]
	case !r.Video && len(call.Args) > 0:
		r.Output, r.Inputs = call.Args[0], call.Args[1:]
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
	return answer(call, r, res)
}

func answer(call provider.Call, r client.Request, res client.Result) contract.Outcome {
	data := fields{
		"output": r.Output, "width": res.Width, "height": res.Height, "frames": res.Frames,
		"duration_ms": res.Centiseconds * 10, "repeat": res.Repeat, "colors": res.Colors,
	}
	if r.Video {
		data["input"] = r.Inputs[0]
	} else {
		data["images"] = len(r.Inputs)
	}
	if r.Flags["fixed-color"] != "" {
		data["fixed_color_used"] = res.FixedColor
	}
	text := "gifski.text.done"
	if r.DryRun {
		text = "gifski.text.plan"
		data["dry_run"], data["expected_bytes"] = true, res.Bytes
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Replaces)
	} else {
		data["bytes_written"] = res.Bytes
	}
	provider.PrintLine(call, call.Printer.T(text, fields{
		"Output": provider.Display(r.Output), "Width": res.Width, "Height": res.Height, "Total": res.Frames,
		"Seconds": float64(res.Centiseconds) / 100, "Size": call.Printer.Size(res.Bytes),
	}))
	return contract.Outcome{Data: data}
}
