// Package cjxl provides local JPEG XL encoding commands.
package cjxl

import (
	"context"
	"embed"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/cjxl/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the cjxl commands.
var Provider = provider.Provider{Manifest: manifest, Locales: locales, Skill: skill, Handlers: map[string]provider.Handler{
	"cjxl encode": encode, "cjxl transcode": transcode, "cjxl benchmark": benchmark,
}}

type fields = map[string]any

type writer func(context.Context, provider.Call, client.Request) (client.Result, error)

func api() client.Client { return client.Client{Manifest: manifest} }

func failure(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapError
	var overwrite *client.OverwriteRequiredError
	var conflict *client.ConflictError
	var media *client.InvalidMediaError
	var fixed *client.NotReversibleError
	var invalid *client.InvalidError
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &conflict):
		return provider.Fail(call, client.CodeOutputConflict, "cjxl.error.conflict", "cjxl.hint.conflict", fields{"Path": provider.Display(conflict.Path)})
	case errors.As(err, &media):
		hint := "cjxl.hint.media"
		if call.Path == "cjxl transcode" {
			hint = "cjxl.hint.media.jpeg"
		}
		return provider.Fail(call, client.CodeInvalidMedia, "cjxl.error.media", hint, fields{"Path": provider.Display(media.Path)})
	case errors.As(err, &fixed):
		return provider.Fail(call, client.CodeJPEGNotReversible, "cjxl.error.reversible", "cjxl.hint.reversible", fields{"Path": provider.Display(fixed.Path)})
	case errors.As(err, &invalid):
		return provider.Fail(call, contract.UsageInvalid, "cjxl.error.invalid", "cjxl.hint.invalid."+strings.TrimPrefix(call.Path, "cjxl "), nil)
	}
	return provider.Fail(call, contract.Runtime, "cjxl.error.runtime", "cjxl.hint.runtime", nil)
}

func at(values []string, i int) string {
	if i < len(values) {
		return values[i]
	}
	return ""
}

func tuning(call provider.Call) client.Tuning {
	return client.Tuning{Distance: call.Flags["distance"], Quality: call.Flags["quality"], Effort: call.Flags["effort"], AlphaDistance: call.Flags["alpha-distance"]}
}

func encode(ctx context.Context, call provider.Call) contract.Outcome {
	return write(ctx, call, api().Encode, func(data fields, res client.Result) {
		data["channels"], data["bit_depth"], data["frames"] = res.Channels, res.BitDepth, res.Frames
	})
}

func transcode(ctx context.Context, call provider.Call) contract.Outcome {
	return write(ctx, call, api().Transcode, func(data fields, res client.Result) {
		data["input_bytes"] = res.InputBytes
	})
}

func write(ctx context.Context, call provider.Call, run writer, add func(fields, client.Result)) contract.Outcome {
	req := client.Request{
		Input: at(call.Args, 0), Output: at(call.Args, 1), Tuning: tuning(call),
		Progressive: call.Flags["progressive"] == "true",
		DryRun:      call.Flags["dry-run"] == "true", Force: call.Flags["force"] == "true",
	}
	res, err := run(ctx, call, req)
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) && !req.DryRun && !req.Force {
		confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
		if !confirmed {
			return denied
		}
		req.Force = true
		res, err = run(ctx, call, req)
	}
	if err != nil {
		return failure(call, err)
	}
	data := fields{"input": res.Input, "output": res.Output}
	names := fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output), "Size": call.Printer.Size(res.Bytes)}
	if req.DryRun {
		data["dry_run"] = true
		data["pending_checks"] = provider.PendingWrite(call.Printer, res.Overwrite)
		provider.PrintLine(call, call.Printer.T("cjxl.text.plan", names))
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("cjxl.text.done", names))
	data["bytes_written"], data["width"], data["height"] = res.Bytes, res.Width, res.Height
	data["lossless_verified"] = res.LosslessVerified
	add(data, res)
	return contract.Outcome{Data: data}
}

func benchmark(ctx context.Context, call provider.Call) contract.Outcome {
	m, err := api().Benchmark(ctx, call, at(call.Args, 0), call.Flags["reps"], tuning(call))
	if err != nil {
		return failure(call, err)
	}
	provider.PrintLine(call, call.Printer.T("cjxl.text.benchmark", fields{"Input": provider.Display(m.Input), "Size": call.Printer.Size(m.Bytes), "Speed": m.Speed}))
	return contract.Outcome{Data: fields{
		"input": m.Input, "width": m.Width, "height": m.Height, "reps": m.Reps, "compressed_bytes": m.Bytes,
		"compressed_bytes_exact": m.Exact, "bits_per_pixel": m.BitsPerPixel, "megapixels_per_second": m.Speed,
	}}
}
