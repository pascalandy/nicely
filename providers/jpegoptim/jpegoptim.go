// Package jpegoptim provides bounded local JPEG optimization commands.
package jpegoptim

import (
	"context"
	"embed"
	"errors"

	"github.com/pascalandy/nicely/providers/jpegoptim/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the jpegoptim commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"jpegoptim optimize": optimize, "jpegoptim compress": compress, "jpegoptim strip": strip,
	"jpegoptim convert": convert, "jpegoptim estimate": estimate,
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
		return provider.Fail(call, "JPEGOPTIM_OUTPUT_CONFLICT", "jpegoptim.error.conflict", "jpegoptim.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var input *client.InputError
	if errors.As(err, &input) {
		return provider.Fail(call, "JPEGOPTIM_INVALID_INPUT", "jpegoptim.error.input", "jpegoptim.hint.input", fields{"Path": provider.Display(input.Path)})
	}
	var large *client.TooLargeError
	if errors.As(err, &large) {
		return provider.Fail(call, "JPEGOPTIM_TOO_LARGE", "jpegoptim.error.large", "jpegoptim.hint.large", fields{"Path": provider.Display(large.Path)})
	}
	data := fields{"Path": provider.Display(at(call.Args, 0))}
	var invalid *client.InvalidError
	if errors.As(err, &invalid) {
		return provider.Fail(call, contract.UsageInvalid, "jpegoptim.error.invalid-"+invalid.Part, "jpegoptim.hint.invalid-"+invalid.Part, fields{"Path": provider.Display(invalid.Path)})
	}
	return provider.Fail(call, contract.Runtime, "jpegoptim.error.runtime", "jpegoptim.hint.runtime", data)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

func base(call provider.Call, mode client.Mode) client.Request {
	return client.Request{
		Mode: mode, Input: at(call.Args, 0), Output: at(call.Args, 1),
		DryRun: call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
}

func optimize(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call, client.Optimize)
	req.Threshold = call.Flags["threshold"]
	req.Auto = call.Flags["auto-mode"] == "true"
	return write(ctx, call, req)
}

func compress(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call, client.Compress)
	req.Quality, req.Size = call.Flags["quality"], call.Flags["size"]
	req.Retry = call.Flags["retry"] == "true"
	return write(ctx, call, req)
}

func strip(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call, client.Strip)
	for _, kind := range call.Lists["keep"] {
		req.Keep = append(req.Keep, client.Kind(kind))
	}
	return write(ctx, call, req)
}

func convert(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call, client.Convert)
	req.Progressive = call.Flags["to"] == "progressive"
	return write(ctx, call, req)
}

func estimate(ctx context.Context, call provider.Call) contract.Outcome {
	req := base(call, client.Estimate)
	res, err := (client.Client{Manifest: manifest}).Run(ctx, call, req)
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("jpegoptim.text.estimate", fields{
		"Input": provider.Display(req.Input), "Before": call.Printer.Size(res.Before), "After": call.Printer.Size(res.After),
	}))
	return contract.Outcome{Data: fields{
		"input": req.Input, "bytes_before": res.Before, "bytes_estimated": res.After, "bytes_saved": res.Before - res.After,
		"width": res.Width, "height": res.Height, "progressive": res.Progressive,
	}}
}

func write(ctx context.Context, call provider.Call, req client.Request) contract.Outcome {
	run := func() (client.Result, error) { return (client.Client{Manifest: manifest}).Run(ctx, call, req) }
	res, err := run()
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = run()
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{"input": req.Input, "output": req.Output, "bytes_before": res.Before}
	out := contract.Outcome{Data: data}
	if req.Mode == client.Strip {
		data["rotation_lost"], data["color_profile_lost"], data["extra_data_lost"] = res.RotationLost, res.ProfileLost, res.ExtraLost
		if res.RotationLost || res.ProfileLost || res.ExtraLost {
			out.Warnings = []contract.Problem{{
				Code:    "JPEGOPTIM_APPEARANCE_CHANGED",
				Message: call.Printer.T("jpegoptim.warning.appearance", fields{"Path": provider.Display(req.Input)}),
				Hint:    call.Printer.T("jpegoptim.hint.appearance", nil),
			}}
		}
	}
	if req.DryRun {
		data["dry_run"] = true
		data["overwrite"] = res.Overwrite
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		if res.Estimated {
			data["bytes_estimated"] = res.After
		}
		provider.PrintLine(call, call.Printer.T("jpegoptim.text.plan", fields{"Input": provider.Display(req.Input), "Output": provider.Display(req.Output)}))
		return out
	}
	provider.PrintLine(call, call.Printer.T("jpegoptim.text.done", fields{
		"Output": provider.Display(req.Output), "Before": call.Printer.Size(res.Before), "After": call.Printer.Size(res.After),
	}))
	data["bytes_written"], data["bytes_saved"] = res.After, res.Before-res.After
	data["width"], data["height"], data["progressive"], data["optimized"] = res.Width, res.Height, res.Progressive, res.Optimized
	switch req.Mode {
	case client.Compress:
		if req.Size != "" {
			data["target_met"] = res.Sized
		}
	case client.Strip:
		data["segments_removed"] = res.Removed
		data["pixels_verified"] = res.Verified
	default:
		data["pixels_verified"] = res.Verified
	}
	return out
}
